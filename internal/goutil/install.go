package goutil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// CanUseGoCmd check whether go command install in the system.
func CanUseGoCmd() error {
	_, err := exec.LookPath(goExe)
	return err
}

// InstallLatest execute "$ go install <importPath>@latest".
func InstallLatest(importPath string) error {
	return InstallLatestWithContext(context.Background(), importPath)
}

// InstallLatestWithContext executes "$ go install <importPath>@latest".
func InstallLatestWithContext(ctx context.Context, importPath string) error {
	return InstallWithContext(ctx, importPath, "latest")
}

// InstallMainOrMaster execute "$ go install <importPath>@main" or "$ go install <importPath>@master".
func InstallMainOrMaster(importPath string) error {
	return InstallMainOrMasterWithContext(context.Background(), importPath)
}

// InstallMainOrMasterWithContext executes "$ go install <importPath>@main"
// or "$ go install <importPath>@master" with context cancellation support.
//
// The @master fallback is taken only when @main fails because the main branch
// does not exist. Build failures, network/proxy/auth errors, timeouts, and
// cancellations on @main are returned as-is and never trigger a @master install
// (#340).
func InstallMainOrMasterWithContext(ctx context.Context, importPath string) error {
	mainErr := InstallWithContext(ctx, importPath, "main")
	if mainErr == nil {
		return nil
	}
	// A canceled/expired context would just hit @master too; surface the @main
	// error instead of retrying.
	if ctx != nil && ctx.Err() != nil {
		return mainErr
	}
	// Only a missing main branch justifies trying @master.
	if !IsBranchNotFound(mainErr, "main") {
		return mainErr
	}

	masterErr := InstallWithContext(ctx, importPath, "master")
	if masterErr == nil {
		return nil
	}
	const errMsg = "cannot update with @master or @main using the 'gup'. please update manually."
	return fmt.Errorf("%s\n%w", errMsg, masterErr)
}

// Install executes "$ go install <importPath>@<version>".
func Install(importPath, version string) error {
	return InstallWithContext(context.Background(), importPath, version)
}

// InstallWithContext executes "$ go install <importPath>@<version>".
//
// When ctx carries build flags for importPath (see WithInheritedBuild), it
// first runs "$ go install <flags> <importPath>@<version>" and falls back to
// the command above if that build fails.
//
// When ctx carries a toolchain floor (see WithMinGoToolchain) that is newer than
// the toolchain the go command would use, the install runs with
// GOTOOLCHAIN=<floor>+auto so the go command downloads that toolchain instead
// of building with an older Go.
func InstallWithContext(ctx context.Context, importPath, version string) error {
	if importPath == "command-line-arguments" {
		return errors.New("is devel-binary copied from local environment")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	toolchain, err := goToolchainEnv(ctx)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return installContextError(importPath, version, nil, ctxErr)
		}
		return fmt.Errorf("can't install %s: %w", importPath, err)
	}

	var stderr bytes.Buffer
	cmd := goCommandContext(ctx, "install", fmt.Sprintf("%s@%s", importPath, version))
	cmd.Stderr = &stderr
	cmd.Env = installEnv(ctx, cmd.Env, toolchain)

	// Try the flags recorded in the binary being replaced first (#579). If
	// there are none, or that build fails, the ordinary install below runs
	// unchanged, so its result and error decide the outcome as before.
	ok, flags := tryInheritedInstall(ctx, importPath, version, cmd.Env)
	if ok {
		return nil
	}
	// --timeout bounds both builds together. If the deadline passed during the
	// build with the recorded flags, that is the command to name.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return installContextError(importPath, version, flags, ctxErr)
	}

	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return installContextError(importPath, version, nil, ctxErr)
		}
		// A killed subprocess (e.g. SIGKILL) often writes nothing to stderr, so
		// fall back to err (e.g. "signal: killed") to always name a cause.
		detail := stderr.String()
		if strings.TrimSpace(detail) == "" {
			detail = err.Error()
		}
		if toolchain != "" {
			return fmt.Errorf("can't install %s with %s=%s (the Go the installed binary was built with):\n%s", importPath, envGoToolchain, toolchain, detail)
		}
		return fmt.Errorf("can't install %s:\n%s", importPath, detail)
	}
	return nil
}

// installCommandLine renders `go install [flags] path@version` for a message,
// quoting a flag that contains a space so the line can be pasted into a shell.
func installCommandLine(importPath, version string, flags []string) string {
	parts := []string{"go", "install"}
	for _, f := range flags {
		if strings.ContainsAny(f, " \t") {
			f = `"` + f + `"`
		}
		parts = append(parts, f)
	}
	return strings.Join(append(parts, importPath+"@"+version), " ")
}

// installContextError reports an install stopped by --timeout or cancellation.
// flags are the build flags of the install that was running, if any, so the
// command it names is the one that ran out of time.
func installContextError(importPath, version string, flags []string, ctxErr error) error {
	if errors.Is(ctxErr, context.DeadlineExceeded) {
		return fmt.Errorf("install of %s timed out; run `%s` manually or raise --timeout (0 disables it): %w",
			importPath, installCommandLine(importPath, version, flags), ctxErr)
	}
	return fmt.Errorf("install of %s canceled: %w", importPath, ctxErr)
}

// installDirKey is the context key for the directory an install writes to.
type installDirKey struct{}

// WithInstallDir returns a copy of ctx asking the install functions to write
// the binary into dir (GOBIN=dir for that one `go install`) instead of the
// configured $GOBIN. update uses it to rebuild a binary whose file name differs
// from the one `go install` would give it: the build goes to a scratch
// directory, and the caller moves it over the renamed file.
func WithInstallDir(ctx context.Context, dir string) context.Context {
	return context.WithValue(ctx, installDirKey{}, dir)
}

// installEnv returns the environment for a `go install` run under ctx. base is
// the command's environment so far; nil means gup's own, and is returned
// unchanged when there is nothing to add.
func installEnv(ctx context.Context, base []string, toolchain string) []string {
	dir, ok := ctx.Value(installDirKey{}).(string)
	if !ok {
		dir = ""
	}
	if toolchain == "" && dir == "" {
		return base
	}
	env := base
	if env == nil {
		env = os.Environ()
	}
	if toolchain != "" {
		env = append(env, envGoToolchain+"="+toolchain)
	}
	if dir != "" {
		env = append(env, keyGoBin+"="+dir)
	}
	return env
}

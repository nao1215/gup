// Command runner bootstraps gup's offline end-to-end suite and hands the specs
// to atago.
//
// It builds gup, the test module proxy, the lock holder and the hard linker,
// starts that proxy, warms a shared module cache, points every toolchain
// variable at a throwaway temp tree, and runs the atago specs classified for
// this operating system. The developer's real $HOME, ~/.config/gup and $GOBIN
// are never touched, and no network access is required.
//
// The test DEFINITIONS are the atago YAML under e2e/atago; this program is only
// the environment bootstrap. It is Go rather than the shell script it replaces
// because the suite now runs on Windows too, and a bash bootstrap would make the
// Windows leg depend on Git Bash being installed -- a test that passes because of
// the runner image rather than because of gup. Everything here (process
// launching, temp trees, path handling, the read-only module cache cleanup) is
// what the standard library does portably anyway.
//
// Usage:
//
//	go run ./e2e/runner                 # every spec classified for this OS
//	go run ./e2e/runner --filter update # extra flags are passed through to atago
//	COVER=1 go run ./e2e/runner         # build a coverage-instrumented gup
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nao1215/gup/e2e/internal/osmatrix"
)

// warmModules are the fixture modules the offline proxy serves. Installing them
// once into a shared module cache keeps the measured scenarios free of
// "downloading ..." progress on stderr, which strict stderr assertions would
// otherwise see. The deliberately broken fixtures are warmed too (their failures
// ignored) so only their zips end up cached.
var warmModules = []string{
	"gup.test/uptodate@v1.0.0",
	"gup.test/outdated@v1.0.0",
	"gup.test/outdated@v1.1.0",
	"gup.test/pinnable@v1.0.0",
	"gup.test/pinnable@v1.1.0",
	"gup.test/maintool@main",
	"gup.test/mastertool@master",
	"gup.test/badmaintool@v1.0.0",
	"gup.test/badmaintool@main",
	"gup.test/badmaintool@master",
	"gup.test/moved/cmd/tool@v1.0.0",
	"gup.test/moved@v1.1.0",
	"gup.test/replaced@v1.0.0",
	"gup.test/replaced@v1.1.0",
	"gup.test/badzip@v1.0.0",
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		if _, writeErr := fmt.Fprintf(os.Stderr, "e2e: %v\n", err); writeErr != nil {
			os.Exit(1)
		}
		var exit *exitError
		if errors.As(err, &exit) {
			os.Exit(exit.code)
		}
		os.Exit(1)
	}
}

// exitError carries an exit status out of run, so a failing atago run exits with
// atago's own status instead of a generic 1.
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string { return e.err.Error() }
func (e *exitError) Unwrap() error { return e.err }

func run(args []string) (err error) {
	repoRoot, err := findRepoRoot()
	if err != nil {
		return err
	}
	e2eDir := filepath.Join(repoRoot, "e2e")

	if _, err := exec.LookPath("atago"); err != nil {
		return fmt.Errorf("atago is not installed. Install it from https://github.com/nao1215/atago\n"+
			"e2e: e.g. 'go install github.com/nao1215/atago@latest' (CI uses nao1215/setup-atago): %w", err)
	}

	// Anything the caller passed that is not a flag is an explicit target, so
	// `go run ./e2e/runner e2e/atago/pin.atago.yaml` still works; otherwise the
	// classification table decides what runs here.
	atagoArgs := append([]string{}, args...)
	if !hasTarget(args) {
		targets, err := osmatrix.TargetsFor(e2eDir, runtime.GOOS)
		if err != nil {
			return err
		}
		atagoArgs = append(atagoArgs, targets...)
		if _, err := fmt.Printf("e2e: %s: running %d of %d spec files (see e2e/%s)\n",
			runtime.GOOS, len(targets), countSpecs(e2eDir), osmatrix.MatrixFileName); err != nil {
			return err
		}
	}

	tmp, err := os.MkdirTemp("", "gup-e2e-")
	if err != nil {
		return fmt.Errorf("can not create the e2e temp tree: %w", err)
	}
	defer func() { err = errors.Join(err, removeAllForce(tmp)) }()

	binDir := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(binDir, 0o750); err != nil {
		return fmt.Errorf("can not create the e2e bin directory: %w", err)
	}

	if err := buildBinaries(repoRoot, binDir); err != nil {
		return err
	}

	proxyURL, stopProxy, err := startProxy(binDir, tmp)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stopProxy()) }()

	// Shared, offline toolchain settings inherited by every scenario. Per-scenario
	// HOME/GOBIN/GOPATH isolation comes from each spec's `env:` + ${workdir}.
	toolchainEnv := map[string]string{
		"GOPROXY":     proxyURL,
		"GOSUMDB":     "off",
		"GOFLAGS":     "-mod=mod",
		"GOTOOLCHAIN": "local",
		"GOMODCACHE":  filepath.Join(tmp, "gomodcache"),
		"GOCACHE":     filepath.Join(tmp, "gocache"),
	}
	for k, v := range toolchainEnv {
		if err := os.Setenv(k, v); err != nil {
			return fmt.Errorf("can not set %s: %w", k, err)
		}
	}

	if err := isolateHostDirs(); err != nil {
		return err
	}

	if _, err := fmt.Println("e2e: warming module cache..."); err != nil {
		return err
	}
	if err := warmCache(tmp); err != nil {
		return err
	}

	// Put the e2e-built gup first on PATH so the specs exercise that exact binary.
	if err := os.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
		return fmt.Errorf("can not extend PATH: %w", err)
	}

	if _, err := fmt.Printf("e2e: GOPROXY=%s\n", proxyURL); err != nil {
		return err
	}
	atago := exec.Command("atago", append([]string{"run"}, atagoArgs...)...) // #nosec G204 G702 -- a fixed command with author-supplied spec targets
	atago.Dir = repoRoot
	atago.Stdout = os.Stdout
	atago.Stderr = os.Stderr
	atago.Stdin = os.Stdin
	if err := atago.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return &exitError{code: exit.ExitCode(), err: fmt.Errorf("atago run failed: %w", err)}
		}
		return fmt.Errorf("can not run atago: %w", err)
	}
	return nil
}

// valueFlags are the `atago run` options that take their value as the NEXT
// argument, so the runner can skip that value instead of mistaking it for a spec
// path. Keeping the list explicit is the only way to parse a Go flag package
// command line without reimplementing it: `--filter update` and `--verbose
// specfile` are indistinguishable without knowing which flags take values.
var valueFlags = map[string]bool{
	"artifacts-dir": true,
	"filter":        true,
	"parallel":      true,
	"profile":       true,
	"repeat":        true,
	"report":        true,
	"retry-failed":  true,
	"skip-tag":      true,
	"tag":           true,
}

// hasTarget reports whether the caller named spec files or directories of their
// own, as opposed to passing only atago flags.
//
// Getting this wrong is silent rather than loud: the runner drops the classified
// spec list, atago falls back to searching the whole repository, and the Windows
// leg runs every spec including the ones e2e/os_matrix.tsv excludes -- defeating
// the classification that leg depends on. Two rules were too naive for that.
// "Does not start with a dash" read `update` in `--filter update` as a path.
// "Is a path that exists" still reads `--filter e2e` as one, because e2e IS a
// directory here. So option values are consumed the way the flag package
// consumes them, and only what is left over counts as a target.
func hasTarget(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		// `--` ends the options: everything after it is an operand, however it is
		// spelled. Without this, `-- --oddly-named.atago.yaml` reads as two flags,
		// the classified targets get appended anyway, and atago runs specs the
		// caller did not ask for.
		if arg == "--" {
			return i+1 < len(args)
		}
		if !strings.HasPrefix(arg, "-") {
			return true
		}
		name := strings.TrimLeft(arg, "-")
		// `--flag=value` carries its value inline, so nothing follows to skip.
		if strings.Contains(name, "=") {
			continue
		}
		if valueFlags[name] {
			i++
		}
	}
	return false
}

// countSpecs reports how many spec files exist, for the "running N of M" line
// that makes a reduced OS leg visible in the log rather than silent.
func countSpecs(e2eDir string) int {
	specs, err := osmatrix.SpecFiles(e2eDir)
	if err != nil {
		return 0
	}
	return len(specs)
}

// buildBinaries compiles gup, the offline module proxy, the lock holder and the
// hard linker into binDir.
//
// COVER=1 builds a coverage-instrumented gup so `make coverage` can collect the
// real CLI's runtime coverage: atago passes the environment (including
// GOCOVERDIR, exported by the caller) through to every spec command, so each gup
// child process writes its own covdata on exit. The default path (COVER unset)
// stays identical, keeping `make e2e` fast.
func buildBinaries(repoRoot, binDir string) error {
	gupArgs := []string{"build"}
	if os.Getenv("COVER") != "" {
		if _, err := fmt.Println("e2e: COVER=1 -> building coverage-instrumented gup"); err != nil {
			return err
		}
		gupArgs = append(gupArgs, "-cover", "-covermode=atomic", "-coverpkg=./...")
	}
	gupArgs = append(gupArgs,
		"-ldflags", "-X github.com/nao1215/gup/internal/cmdinfo.Version=v0.0.0-e2e",
		"-o", filepath.Join(binDir, exeName("gup")), ".")

	if _, err := fmt.Println("e2e: building gup, the test proxy, the lock holder and the hard linker..."); err != nil {
		return err
	}
	if err := goRun(repoRoot, gupArgs...); err != nil {
		return fmt.Errorf("can not build gup: %w", err)
	}
	if err := goRun(repoRoot, "build", "-o", filepath.Join(binDir, exeName("testproxy")), "./e2e/testproxy"); err != nil {
		return fmt.Errorf("can not build the test proxy: %w", err)
	}
	// The lock holder is what lets a spec stage contention. gup's lock is the
	// operating system's, so a lock file planted by a fixture holds nothing and
	// gup rightly walks past it; something has to be a live process holding the
	// real lock, and this is it.
	if err := goRun(repoRoot, "build", "-o", filepath.Join(binDir, exeName("lockholder")), "./e2e/lockholder"); err != nil {
		return fmt.Errorf("can not build the lock holder: %w", err)
	}
	// The hard linker stages the other thing a spec cannot declare: a lock path
	// that is a second name for a file holding real data. atago's fixtures write
	// files and symlinks, and a hard link is neither - it is os.Link, which is
	// also the only spelling of it that works on Linux, macOS and Windows alike.
	if err := goRun(repoRoot, "build", "-o", filepath.Join(binDir, exeName("hardlinker")), "./e2e/hardlinker"); err != nil {
		return fmt.Errorf("can not build the hard linker: %w", err)
	}
	// atago's pty step gives a spec a real terminal on every OS, but not the
	// named pipe that Git Bash and MSYS2 use as one on Windows.
	if runtime.GOOS == "windows" {
		if err := goRun(repoRoot, "build", "-o", filepath.Join(binDir, exeName("pipeterm")), "./e2e/pipeterm"); err != nil {
			return fmt.Errorf("can not build the MSYS2 terminal stand-in: %w", err)
		}
	}
	return nil
}

// startProxy launches the offline module proxy and waits for it to report its
// URL, returning that URL and a stop function.
func startProxy(binDir, tmp string) (string, func() error, error) {
	urlFile := filepath.Join(tmp, "proxy.url")
	if _, err := fmt.Println("e2e: starting offline module proxy..."); err != nil {
		return "", nil, err
	}
	proxy := exec.Command(filepath.Join(binDir, exeName("testproxy")), // #nosec G204 -- a binary this program just built
		"-dir", filepath.Join(tmp, "proxy"),
		"-url-file", urlFile,
		"-addr", "127.0.0.1:0")
	proxy.Stdout = os.Stdout
	proxy.Stderr = os.Stderr
	if err := proxy.Start(); err != nil {
		return "", nil, fmt.Errorf("can not start the test proxy: %w", err)
	}
	stop := func() error {
		killErr := proxy.Process.Kill()
		if errors.Is(killErr, os.ErrProcessDone) {
			killErr = nil
		}
		_, waitErr := proxy.Process.Wait()
		return errors.Join(killErr, waitErr)
	}

	// The proxy binds an ephemeral port and writes the resulting URL, so there is
	// nothing to poll but the file.
	for range 100 {
		if raw, err := os.ReadFile(filepath.Clean(urlFile)); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
			return strings.TrimSpace(string(raw)), stop, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return "", nil, errors.Join(errors.New("the test proxy did not report its URL in time"), stop())
}

// warmCache pre-installs the fixture modules into the shared module cache.
// Failures are ignored on purpose: the deliberately broken fixtures are expected
// to fail here, and warming is an optimization, not a precondition.
func warmCache(tmp string) error {
	warmHome := filepath.Join(tmp, "warm")
	gobin := filepath.Join(warmHome, "gobin")
	if err := os.MkdirAll(gobin, 0o750); err != nil {
		return fmt.Errorf("create warm-up GOBIN: %w", err)
	}
	for _, module := range warmModules {
		cmd := exec.Command("go", "install", module) // #nosec G204 -- module names are this file's own constants
		cmd.Env = append(os.Environ(),
			"HOME="+warmHome,
			"USERPROFILE="+warmHome,
			"GOBIN="+gobin,
			"GOPATH="+filepath.Join(warmHome, "gopath"),
		)
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				return err
			}
			if _, writeErr := fmt.Fprintf(os.Stderr, "e2e: warm-up %s failed: %v\n", module, err); writeErr != nil {
				return writeErr
			}
		}
	}
	return nil
}

// goRun runs the go tool in dir with the process environment.
func goRun(dir string, args ...string) error {
	cmd := exec.Command("go", args...) // #nosec G204 -- args are built by this file
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// exeName appends the platform's executable suffix.
func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// findRepoRoot walks up from the working directory to the module root, so the
// runner works from anywhere in the tree.
func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("can not determine the working directory: %w", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("could not find the gup repository root (no go.mod above the working directory)")
		}
		dir = parent
	}
}

// removeAllForce deletes the temp tree, first clearing the read-only bits the Go
// module cache sets. os.RemoveAll cannot delete a read-only file on Windows, and
// a leaked module cache per run adds up fast.
func removeAllForce(root string) error {
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o600)
		if d.IsDir() {
			mode = 0o700
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		return os.Chmod(path, mode) // #nosec G122 -- symlinks are skipped and the tree is this run's own temporary directory
	})
	return errors.Join(walkErr, os.RemoveAll(root))
}

// hostDirEnv lists the host variables that move where gup writes: completion
// files under XDG_DATA_HOME or ZDOTDIR, gup.json under XDG_CONFIG_HOME. The
// specs isolate HOME per scenario, so a value inherited from the developer's
// session would send those writes into their real directories and fail the
// assertions that look under ${workdir}/home. CI runners do not set them, which
// is why only local runs saw it.
var hostDirEnv = []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "ZDOTDIR"} //nolint:gochecknoglobals // fixed list of host environment variables to isolate
// isolateHostDirs unsets hostDirEnv so every scenario starts from its own HOME;
// a spec that needs one of them sets it in its env:.
func isolateHostDirs() error {
	for _, k := range hostDirEnv {
		if err := os.Unsetenv(k); err != nil {
			return fmt.Errorf("can not unset %s: %w", k, err)
		}
	}
	return nil
}

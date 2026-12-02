package cmd

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nao1215/gup/internal/binname"
	"github.com/nao1215/gup/internal/config"
	"github.com/nao1215/gup/internal/fileutil"
	"github.com/nao1215/gup/internal/goutil"
	"github.com/nao1215/gup/internal/print"
	"github.com/spf13/cobra"
	"golang.org/x/mod/semver"
)

var installByVersionCtx = goutil.InstallWithContext //nolint:gochecknoglobals // swapped in tests

func newImportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   cmdNameImport,
		Short: "Install commands according to gup.json",
		Long: `Install commands according to gup.json.

Use export/import if you want to install the same Go binaries
across multiple systems.
First, run 'gup export' on the source environment and copy gup.json.
Then run 'gup import' on the target environment to install the
versions recorded in that gup.json, with the build flags in each entry's
"build" (see 'gup update --help'). GOFLAGS on the target replaces them, and a
tool that does not build with them there is installed without them, with a
warning.`,
		Example: `  gup import
  gup import --file gup.json`,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		Run: func(cmd *cobra.Command, args []string) {
			p := printerFor(cmd)
			OsExit(withStateLock(p, cmd, args, cmdNameImport, func() int {
				return runImport(p, cmd, args)
			}))
		},
	}

	cmd.Flags().BoolP("dry-run", "n", false, "perform the trial update with no changes")
	cmd.Flags().BoolP("notify", "N", false, "enable desktop notifications")
	cmd.Flags().StringP("file", "f", "", "specify gup.json file path to import")
	mustMarkFileFlagAsJSON(cmd)
	cmd.Flags().IntP("jobs", "j", runtime.NumCPU(), "specify the number of CPU cores to use")
	mustRegisterFlagCompletion(cmd, "jobs", completeNCPUs)
	addTimeoutFlag(cmd)

	return cmd
}

func runImport(p *print.Printer, cmd *cobra.Command, _ []string) int {
	if err := ensureGoCommandAvailable(); err != nil {
		p.Err(err)
		return 1
	}

	dryRun, err := getFlagBool(cmd, "dry-run")
	if err != nil {
		p.Err(err)
		return 1
	}

	confFile, err := getFlagString(cmd, "file")
	if err != nil {
		p.Err(err)
		return 1
	}
	confFile, err = config.ResolveImportFilePath(confFile)
	if err != nil {
		p.Err(err)
		return 1
	}

	notify, err := getFlagBool(cmd, "notify")
	if err != nil {
		p.Err(err)
		return 1
	}

	cpus, err := getFlagInt(cmd, "jobs")
	if err != nil {
		p.Err(err)
		return 1
	}
	cpus = clampJobs(cpus)

	timeout, err := getTimeoutFlag(cmd)
	if err != nil {
		p.Err(err)
		return 1
	}

	if !fileutil.IsFile(confFile) {
		p.Err(fmt.Errorf("%s is not found", confFile))
		return 1
	}

	pkgs, err := config.ReadConfFile(confFile)
	if err != nil {
		p.Err(err)
		return 1
	}

	if len(pkgs) == 0 {
		// An empty manifest is what `gup export` writes on a machine with no Go
		// binaries, so importing it must succeed: the round trip is a no-op, not
		// an error (#422).
		p.Info(confFile + " lists no packages; nothing to import")
		return 0
	}

	p.Info("start import based on " + confFile)
	return installFromConfig(p, pkgs, dryRun, notify, cpus, timeout)
}

func installFromConfig(pr *print.Printer, pkgs []goutil.Package, dryRun, notification bool, cpus int, timeout time.Duration) (exitCode int) {
	dryRunManager := goutil.NewGoPaths()
	// Read before dry run points GOBIN at a scratch directory: the binaries
	// already installed are the ones in the real $GOBIN.
	installedDir, gobinErr := goutil.GoBin()
	if gobinErr != nil {
		installedDir = ""
	}
	if err := checkDistinctNames(pkgs); err != nil {
		pr.Err(err)
		return 1
	}

	// A binary built for another target is never "already installed" here.
	// The probe is bounded like an install, and when it fails every entry is
	// installed as before.
	target := installTarget(timeout)

	if dryRun {
		if err := dryRunManager.StartDryRunMode(); err != nil {
			pr.Err(fmt.Errorf("can not change to dry run mode: %w", err))
			return 1
		}
		// Restore the environment and remove the temp dir via defer so it runs
		// even if a package install panics (see issue #297).
		defer func() {
			if err := dryRunManager.EndDryRunMode(); err != nil {
				pr.Err(fmt.Errorf("can not change dry run mode to normal mode: %w", err))
				exitCode = 1
			}
		}()
	}

	installer := func(ctx context.Context, p goutil.Package) updateResult {
		ver, err := versionFromConfig(p)
		if err != nil {
			return updateResult{
				updated: false,
				pkg:     p,
				err:     fmt.Errorf("%s: %w", p.Name, err),
			}
		}
		if p.ImportPath == "" {
			return updateResult{
				updated: false,
				pkg:     p,
				err:     fmt.Errorf("%s: import path is empty", p.Name),
			}
		}

		// Store resolved version for display in the result loop
		if p.Version == nil {
			p.Version = &goutil.Version{}
		}
		p.Version.Current = ver

		if alreadyInstalled(installedDir, target, p, ver) {
			return updateResult{pkg: p, skipped: true, skipReason: "already installed at " + ver}
		}

		// Install with the entry's "build" flags, if any (#579), under the same
		// rules as update: GOFLAGS wins, and a build that fails with them is
		// retried without them and reported by warnDroppedBuildFlags.
		ctx = goutil.WithInheritedBuild(ctx, p)
		// The entry's name is the file to create, so a tool exported under a
		// name of its own comes back under that name.
		install := func(ctx context.Context) error { return installByVersionCtx(ctx, p.ImportPath, ver) }
		if err := installAs(ctx, localBinaryName(p.Name), p.ImportPath, install); err != nil {
			return updateResult{
				updated: false,
				pkg:     p,
				err:     fmt.Errorf("%s: %w", p.Name, err),
			}
		}
		warnDroppedBuildFlags(ctx, pr, p.Name)

		return updateResult{
			updated: true,
			pkg:     p,
			err:     nil,
		}
	}

	result, _ := executePackages(pr, pkgs, cpus, timeout, installer, func(prefix string, v updateResult) {
		if v.skipped {
			pr.Info(fmt.Sprintf("%s skip %s: %s", prefix, v.pkg.Name, v.skipReason))
			return
		}
		pr.Info(fmt.Sprintf("%s %s@%s", prefix, v.pkg.ImportPath, v.pkg.Version.Current))
	})

	desktopNotifyIfNeeded(pr, result, notification)
	return result
}

// targetProbeLimit bounds the `go env` call that reads the build target when
// --timeout does not give a shorter limit.
const targetProbeLimit = 30 * time.Second

// installTarget returns the target `go install` builds for, or the zero
// BuildTarget when it cannot be read within the limit.
func installTarget(timeout time.Duration) goutil.BuildTarget {
	limit := targetProbeLimit
	if timeout > 0 && timeout < limit {
		limit = timeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	target, err := goutil.InstallTarget(ctx)
	if err != nil {
		return goutil.BuildTarget{}
	}
	return target
}

// checkDistinctNames rejects a gup.json in which two entries would install to
// the same file in $GOBIN, such as "tool" and "tool.exe" outside Windows: the
// second install would replace the first and both would be reported done.
func checkDistinctNames(pkgs []goutil.Package) error {
	byFile := make(map[string]string, len(pkgs))
	for _, p := range pkgs {
		file := binname.NormalizeForMatch(localBinaryName(p.Name))
		if file == "" {
			continue
		}
		if other, ok := byFile[file]; ok {
			return fmt.Errorf("entries %q and %q in gup.json both install to %s; rename one of them", other, p.Name, localBinaryName(p.Name))
		}
		byFile[file] = p.Name
	}
	return nil
}

// alreadyInstalled reports whether dir holds the binary for entry p, built for
// target from the same import path at version ver with the same build flags,
// so installing it again would change nothing. A version that is not a fixed
// release or pseudo-version ("latest", a branch) is never treated as installed,
// nor is anything when the target is unknown.
func alreadyInstalled(dir string, target goutil.BuildTarget, p goutil.Package, ver string) bool {
	if dir == "" || target.GOOS == "" || !semver.IsValid(ver) {
		return false
	}
	name := localBinaryName(p.Name)
	if !isSafeBinaryName(name) {
		return false
	}
	got, ok := goutil.InstalledBuild(filepath.Join(dir, name))
	return ok &&
		got.ImportPath == p.ImportPath &&
		got.Version == ver &&
		got.Target == target &&
		got.Spec.Equal(p.Inherited.Spec())
}

func versionFromConfig(pkg goutil.Package) (string, error) {
	if pkg.Version == nil {
		return "", errors.New("version is missing in gup.json")
	}
	ver := strings.TrimSpace(pkg.Version.Current)
	if ver == "" {
		return "", errors.New("version is empty in gup.json")
	}
	if ver == develVersionParen || ver == develVersion {
		return latestKeyword, nil
	}
	return ver, nil
}

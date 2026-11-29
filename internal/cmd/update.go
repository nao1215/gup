package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/nao1215/gup/internal/configstate"
	"github.com/nao1215/gup/internal/goutil"
	"github.com/nao1215/gup/internal/notify"
	"github.com/nao1215/gup/internal/pkgselect"
	"github.com/nao1215/gup/internal/print"
	"github.com/spf13/cobra"
)

const resetBuildSettingsFlag = "reset-build-settings"

const latestKeyword = "latest"

func newUpdateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   cmdNameUpdate,
		Short: "Update binaries installed by 'go install'",
		Example: `  gup update
  gup update --dry-run
  gup update --exclude foo,bar`,
		Long: `Update binaries installed by 'go install'

If you execute '$ gup update', gup gets the package path of all commands
under $GOPATH/bin and automatically updates commands to the latest version,
using the current installed Go toolchain. A binary built with a newer Go than
the installed one is rebuilt with that newer Go (downloaded by the go command,
as GOTOOLCHAIN=auto allows), so an update never lowers the Go a binary uses.`,
		Run: func(cmd *cobra.Command, args []string) {
			p := printerFor(cmd)
			OsExit(withStateLock(p, cmd, args, cmdNameUpdate, func() int {
				return gup(defaultDependencies(), p, cmd, args)
			}))
		},
		ValidArgsFunction: completePathBinaries,
	}
	cmd.Flags().BoolP("dry-run", "n", false, "perform the trial update with no changes")
	cmd.Flags().BoolP("notify", "N", false, "enable desktop notifications")
	cmd.Flags().StringSliceP("exclude", "e", []string{}, "specify binaries which should not be updated (delimiter: ',')")
	mustRegisterFlagCompletion(cmd, "exclude", completePathBinaries)
	cmd.Flags().StringSliceP("main", "m", []string{}, "specify binaries which update by @main or @master (delimiter: ',')")
	mustRegisterFlagCompletion(cmd, "main", completePathBinaries)
	cmd.Flags().StringSlice("master", []string{}, "specify binaries which update by @master (delimiter: ',')")
	mustRegisterFlagCompletion(cmd, "master", completePathBinaries)
	cmd.Flags().StringSlice(latestKeyword, []string{}, "specify binaries which update by @latest (delimiter: ',')")
	mustRegisterFlagCompletion(cmd, latestKeyword, completePathBinaries)
	// cmd.Flags().BoolP("main-all", "M", false, "update all binaries by @main or @master (delimiter: ',')")
	cmd.Flags().IntP("jobs", "j", runtime.NumCPU(), "specify the number of CPU cores to use")
	mustRegisterFlagCompletion(cmd, "jobs", completeNCPUs)
	cmd.Flags().Bool(resetBuildSettingsFlag, false, "rebuild selected binaries with the current Go build settings")
	cmd.Flags().Bool("ignore-go-update", false, "ignore updates to the Go toolchain")
	cmd.Flags().Bool("json", false, "output result as machine-readable JSON")
	cmd.Flags().BoolP("quiet", "q", false, "suppress up-to-date lines; show only updated/failed binaries plus a summary")
	cmd.Flags().StringP("file", "f", "", "specify gup.json file path to read/write saved update channels")
	mustMarkFileFlagAsJSON(cmd)
	addTimeoutFlag(cmd)

	return cmd
}

// updateOpts holds the parsed command-line flags for the update command.
type updateOpts struct {
	resetBuildSettings bool
	resetGOOS          string // Host OS of the go command when resetting settings.
	dryRun             bool
	notify             bool
	cpus               int // already clamped to >= 1
	ignoreGoUpdate     bool
	jsonOut            bool
	quiet              bool
	timeout            time.Duration
	excludePkgList     []string
	mainPkgNames       []string
	masterPkgNames     []string
	latestPkgNames     []string
	confFile           string
}

// parseUpdateFlags reads every flag of the update command in one place so gup()
// handles a flag error exactly once. The returned cpus value is already clamped.
func parseUpdateFlags(cmd *cobra.Command) (updateOpts, error) {
	var opts updateOpts
	var err error

	if opts.dryRun, err = getFlagBool(cmd, "dry-run"); err != nil {
		return updateOpts{}, err
	}
	if opts.notify, err = getFlagBool(cmd, "notify"); err != nil {
		return updateOpts{}, err
	}
	if opts.cpus, err = getFlagInt(cmd, "jobs"); err != nil {
		return updateOpts{}, err
	}
	opts.cpus = clampJobs(opts.cpus)
	if opts.ignoreGoUpdate, err = getFlagBool(cmd, "ignore-go-update"); err != nil {
		return updateOpts{}, err
	}
	if opts.resetBuildSettings, err = getFlagBool(cmd, resetBuildSettingsFlag); err != nil {
		return updateOpts{}, err
	}
	if opts.jsonOut, err = getFlagBool(cmd, "json"); err != nil {
		return updateOpts{}, err
	}
	if opts.quiet, err = getFlagBool(cmd, "quiet"); err != nil {
		return updateOpts{}, err
	}
	if opts.timeout, err = getTimeoutFlag(cmd); err != nil {
		return updateOpts{}, err
	}
	if opts.excludePkgList, err = getFlagStringSlice(cmd, "exclude"); err != nil {
		return updateOpts{}, err
	}
	if opts.mainPkgNames, err = getFlagStringSlice(cmd, "main"); err != nil {
		return updateOpts{}, err
	}
	if opts.masterPkgNames, err = getFlagStringSlice(cmd, "master"); err != nil {
		return updateOpts{}, err
	}
	if opts.latestPkgNames, err = getFlagStringSlice(cmd, latestKeyword); err != nil {
		return updateOpts{}, err
	}
	if opts.confFile, err = getFlagString(cmd, "file"); err != nil {
		return updateOpts{}, err
	}
	return opts, nil
}

// gup is main sequence.
// All errors are handled in this function.
//
// deps carries the go-toolchain operations (version lookups and per-channel
// installs) so the update flow takes its collaborators explicitly. Production
// passes defaultDependencies(); tests inject fakes.
func gup(deps dependencies, p *print.Printer, cmd *cobra.Command, args []string) int {
	if err := ensureGoCommandAvailable(); err != nil {
		p.Err(err)
		return 1
	}

	opts, err := parseUpdateFlags(cmd)
	if err != nil {
		p.Err(err)
		return 1
	}

	sel, err := pkgselect.PackageInfoByTargets(p, args)
	if err != nil {
		p.Err(err)
		return 1
	}
	pkgs := sel.Packages
	// When the installed Go version can't be detected, behave as
	// --ignore-go-update so a transient "go version" failure does not force
	// every binary to reinstall (see issue #296).
	opts.ignoreGoUpdate = opts.ignoreGoUpdate || sel.Toolchain.Version == ""

	pkgselect.WarnMissing(sel.Missing, sel.Installed, func(msg string) { p.Warn(msg) })
	if len(pkgs) == 0 {
		// Nothing matched before --exclude was applied. With explicit targets
		// that means every name the user typed was wrong: a usage error. Without
		// any, it is a normal first-run condition handled the same way as check,
		// whatever --exclude says -- an exclude list shared between machines
		// (Topgrade's gup_exclude) must not fail a machine with no Go binaries
		// yet (#422).
		return handleEmptyEnvironment(p, opts.confFile, opts.jsonOut, len(args) != 0,
			"unable to update package: no package information or no package under $GOBIN")
	}

	pkgselect.WarnUnmatchedExcludes(opts.excludePkgList, sel.Installed, func(msg string) { p.Warn(msg) })
	// In JSON mode the human-readable "Exclude ..." notice is suppressed so
	// STDOUT stays valid JSON (the notice goes to STDOUT via p.Info, which
	// would otherwise break machine-readable output; see issue #291).
	excludeNotify := func(string) {}
	if !opts.jsonOut {
		excludeNotify = func(msg string) { p.Info(msg) }
	}
	pkgs = pkgselect.Exclude(pkgs, opts.excludePkgList, excludeNotify)

	if len(pkgs) == 0 {
		// --exclude filtered out everything that was selected. A filter that
		// leaves nothing to do is not a failure: there is simply nothing to
		// update (#422).
		return handleNothingSelected(p, opts.confFile, opts.jsonOut, allExcludedMessage)
	}

	// When both the user-level config and ./gup.json exist and no --file is
	// given, fail fast instead of silently choosing one (#342), consistent with
	// import and check.
	//
	// This is the same resolution the state lock was taken from, not a second one:
	// resolving again could land on a different file (another process creating
	// ./gup.json while this update runs) and write it while holding a lock on the
	// file that was resolved first.
	confPaths, err := resolveConfigPaths(cmd, opts.confFile)
	if err != nil {
		p.Err(err)
		return 1
	}
	confReadPath := confPaths.readTarget

	// A malformed or unreadable config must fail fast instead of silently
	// falling back to @latest, which would update from the wrong channel and
	// then persist that downgrade back to gup.json (#369).
	confPkgs, err := configstate.ReadFileIfExists(confReadPath)
	if err != nil {
		p.Err(err)
		return 1
	}

	// sel.Missing targets were already reported as "not found ... in $GOBIN" above;
	// pass them so ResolveChannels does not emit a second, redundant notice for a
	// name listed both as a positional target and in --main/--master/--latest.
	channelMap, pinnedMap, err := configstate.ResolveChannels(pkgs, confPkgs, opts.mainPkgNames, opts.masterPkgNames, opts.latestPkgNames,
		sel.Missing, func(msg string) { p.Warn(msg) })
	if err != nil {
		p.Err(err)
		return 1
	}

	if opts.resetBuildSettings {
		opts.resetGOOS, _, _ = strings.Cut(sel.Toolchain.Host, "/")
		if opts.resetGOOS == "" {
			opts.resetGOOS = runtime.GOOS
		}
	} else {
		useHostArchitecture(pkgs, sel.Toolchain.Host)
	}
	result, succeededPkgs, renamedPkgs := updateWithChannels(deps, p, pkgs, opts, channelMap, pinnedMap)

	if opts.dryRun {
		return result
	}
	settingsCleared := opts.resetBuildSettings && configstate.ClearSavedBuildSettings(confPkgs, succeededPkgs, renamedPkgs)
	saveChannels := configstate.ShouldPersistChannels(opts.mainPkgNames, opts.masterPkgNames, opts.latestPkgNames) || len(renamedPkgs) > 0
	if saveChannels {
		confPkgs = configstate.MergePackages(confPkgs, succeededPkgs, channelMap, renamedPkgs)
	}
	if saveChannels || settingsCleared {
		// The write goes to the file the lock was taken on, following the symlink
		// exactly once: resolving it again here could land somewhere else.
		if err := writeConfigFile(confPaths.writeTarget, confPkgs); err != nil {
			p.Warn("failed to write " + confPaths.write + ": " + err.Error())
			if settingsCleared {
				return 1
			}
		}
	}

	return result
}

// Let Go select the local target when the install will replace the selected file.
func useHostArchitecture(pkgs []goutil.Package, host string) {
	goos, arch, ok := strings.Cut(host, "/")
	if !ok || goos == "" || arch == "" {
		// Under emulation gup's GOARCH can differ from the go command's.
		goos, arch, host = runtime.GOOS, "", "Go's default architecture"
	}
	for i := range pkgs {
		p := &pkgs[i]
		if p.Name != goInstallName(p.ImportPath, goos) {
			continue
		}
		settings := p.BuildSettings
		oldOS, oldArch := settings["GOOS"], settings["GOARCH"]
		delete(settings, "GOOS")
		delete(settings, "GOARCH")
		if oldOS == "" || oldArch == "" || (oldOS == goos && oldArch == arch) {
			continue
		}
		// For an unknown host architecture, let go env resolve CPU settings at install time.
		if oldOS != goos || arch != "" {
			p.BuildSettings = settings.Portable()
		}
		p.SkippedBuildSettings = append(p.SkippedBuildSettings, "target "+oldOS+"/"+oldArch+" (using "+host+")")
	}
}

type updateResult struct {
	updated     bool
	pkg         goutil.Package
	err         error
	renamedFrom string // original binary name if renamed during update
	skipped     bool   // true when the package was intentionally skipped (no error)
	skipReason  string // human-readable reason when skipped is true
	status      string // machine-readable status for --json output (see jsonout.go)
}

func updateWithChannels(deps dependencies, pr *print.Printer, pkgs []goutil.Package, opts updateOpts, channelMap map[string]goutil.UpdateChannel, pinnedMap map[string]string) (exitCode int, succeeded []goutil.Package, renamed map[string]string) {
	verCache := deps.newVerCache()

	if !opts.jsonOut && !opts.quiet {
		pr.Info("update binary under $GOPATH/bin or $GOBIN")
	}
	if opts.dryRun {
		dryRunManager := goutil.NewGoPaths()
		if err := dryRunManager.StartDryRunMode(); err != nil {
			pr.Err(fmt.Errorf("can not change to dry run mode: %w", err))
			notify.Warn(pr, "gup", "Can not change to dry run mode")
			return 1, nil, nil
		}
		// Restore the environment and remove the temp dir via defer so it runs
		// even if a package update panics (see issue #297).
		defer func() {
			if err := dryRunManager.EndDryRunMode(); err != nil {
				pr.Err(fmt.Errorf("can not change dry run mode to normal mode: %w", err))
				exitCode = 1
			}
		}()
	}

	binDir, err := goutil.GoBin()
	if err != nil {
		pr.Err(err)
		return 1, nil, nil
	}
	updater := func(ctx context.Context, p goutil.Package) updateResult {
		settings := p.BuildSettings
		if opts.resetBuildSettings {
			settings = nil
		}
		ctx = goutil.WithBuildSettings(ctx, settings, binDir)
		originalName := p.Name
		// Resolve the update channel up front so the skip/update decision is
		// derived from the version the selected channel would install, not from
		// @latest. Without this, a package tracked on @main/@master would
		// piggyback on the @latest lookup and could be skipped or updated
		// incorrectly (see issue #292).
		channel := configstate.PackageChannel(p.Name, p.UpdateChannel, channelMap)
		p.UpdateChannel = channel

		// Reinstalling must not build the binary with an older Go than it has now.
		goBefore := ""
		if p.GoVersion != nil {
			goBefore = p.GoVersion.Current
			ctx = goutil.WithMinGoToolchain(ctx, goBefore)
		}

		// A pinned package is installed at its exact recorded version and never
		// resolves @latest/@main/@master, so it is handled entirely separately from
		// the channel-version lookup below.
		if channel == goutil.UpdateChannelPinned {
			p.PinnedVersion = pinnedMap[p.Name]
			res := updatePinned(deps, ctx, p, opts)
			if res.updated && res.pkg.GoVersion != nil {
				warnGoDowngrade(pr, res.pkg.Name, goBefore, res.pkg.GoVersion.Current)
			}
			return res
		}

		// Collect online channel version if possible; else always update
		shouldUpdate := true
		modulePathChanged := false
		if p.ModulePath != "" {
			ver, err := verCache.Get(ctx, p.ModulePath, channel)
			if err != nil {
				newPkg, changed := resolveModulePathChange(p, err)
				if !changed {
					return updateResult{
						updated: false,
						pkg:     p,
						err:     fmt.Errorf("%s: %w", p.Name, err),
					}
				}
				modulePathChanged = true
				p = newPkg

				ver, err = verCache.Get(ctx, p.ModulePath, channel)
				if err != nil {
					return updateResult{
						updated: false,
						pkg:     p,
						err:     fmt.Errorf("%s: %w", p.Name, err),
					}
				}
			}
			p.Version.Latest = ver

			// Check if we should update the package
			shouldUpdate = opts.resetBuildSettings || modulePathChanged || !p.IsPackageUpToDate() || (!opts.ignoreGoUpdate && !p.IsGoUpToDate())
		}

		if !shouldUpdate {
			// Up to date once the ignored Go delta is set aside: hide that delta so
			// the rendered line reads "Already up-to-date" instead of a phantom
			// "goX to goY" for a package that is not being reinstalled.
			hideIgnoredGoDelta(&p, opts.ignoreGoUpdate, opts.jsonOut)
			return updateResult{
				updated: false,
				pkg:     p,
				err:     nil,
				status:  statusUpToDate,
			}
		}

		// Run the update
		var updateErr error
		installedViaRetry := false
		if p.ImportPath == "" {
			updateErr = fmt.Errorf("%s is not installed by 'go install' (or permission incorrect)", p.Name)
		} else {
			if err := installWithSelectedVersion(deps, ctx, p, opts.resetGOOS); err != nil {
				newPkg, changed := resolveModulePathChange(p, err)
				if !changed {
					updateErr = fmt.Errorf("%s: %w", p.Name, err)
				} else {
					installedViaRetry = true
					p = newPkg
					if retryErr := installWithSelectedVersion(deps, ctx, p, opts.resetGOOS); retryErr != nil {
						updateErr = fmt.Errorf("%s: %w", originalName, retryErr)
					} else {
						newName := binaryNameFromImportPath(p.ImportPath)
						if err := removeOldBinaryIfRenamed(originalName, newName); err != nil {
							updateErr = fmt.Errorf("%s: %w", originalName, err)
						}
						p.Name = newName
						p.UpdateChannel = channel
					}
				}
			}
		}

		if updateErr == nil {
			// For @latest with no module-path surprises, p.Version.Latest
			// is already correct from verCache; skip expensive buildinfo.ReadFile.
			if p.UpdateChannel != goutil.UpdateChannelLatest || modulePathChanged || installedViaRetry {
				p.SetLatestVer()
			}
			if p.GoVersion != nil {
				p.GoVersion.Latest = deps.builtGoVersion(p.Name, p.GoVersion.Latest)
				warnGoDowngrade(pr, p.Name, goBefore, p.GoVersion.Latest)
			}
		}
		var renamed string
		if updateErr == nil && p.Name != originalName {
			renamed = originalName
		}
		status := statusUpdated
		if updateErr != nil {
			status = statusError
		}
		return updateResult{
			updated:     updateErr == nil,
			pkg:         p,
			err:         updateErr,
			renamedFrom: renamed,
			status:      status,
		}
	}

	var onResult func(prefix string, v updateResult)
	if !opts.jsonOut {
		// In quiet mode show only binaries that were actually updated.
		describe := updateResultStr
		if opts.resetBuildSettings {
			describe = func(p goutil.Package) string { return "rebuilt " + p.Version.Latest + " with current build settings" }
		}
		onResult = resultLineRenderer(pr, opts.quiet,
			func(v updateResult) bool { return v.updated },
			describe)
	}

	// update all packages
	result, results := executePackages(pr, pkgs, opts.cpus, opts.timeout, updater, onResult)

	if !opts.resetBuildSettings {
		for _, r := range results {
			if r.updated {
				warnSkippedBuildSettings(pr, r.pkg)
			}
		}
	}
	if opts.jsonOut {
		if err := encodeJSONPackages(pr, resultsToJSONPackages(results)); err != nil {
			pr.Err(err)
			result = 1
		}
	} else if opts.quiet {
		pr.Info(summarizeResults(results, false))
	}

	desktopNotifyIfNeeded(pr, result, opts.notify)

	succeededPkgs, renamedPkgs := succeededAndRenamed(results)
	return result, succeededPkgs, renamedPkgs
}

func warnSkippedBuildSettings(pr *print.Printer, pkg goutil.Package) {
	if len(pkg.SkippedBuildSettings) != 0 {
		pr.Warn(fmt.Sprintf("%s: could not fully preserve build settings: %s", pkg.Name, strings.Join(pkg.SkippedBuildSettings, ", ")))
	} else if pkg.BuildSettings != nil && len(pkg.BuildSettings) == 0 {
		pr.Warn(pkg.Name + ": no build settings recorded in the installed binary")
	}
}

// succeededAndRenamed derives the successfully-processed packages and the
// old->new rename map from execution results, so the config-persistence logic
// works identically in human-readable and --json modes.
func succeededAndRenamed(results []updateResult) ([]goutil.Package, map[string]string) {
	succeededPkgs := make([]goutil.Package, 0, len(results))
	renamedPkgs := map[string]string{} // oldName -> newName
	for _, v := range results {
		if v.err != nil {
			continue
		}
		succeededPkgs = append(succeededPkgs, v.pkg)
		if v.renamedFrom != "" {
			renamedPkgs[v.renamedFrom] = v.pkg.Name
		}
	}
	return succeededPkgs, renamedPkgs
}

func desktopNotifyIfNeeded(p *print.Printer, result int, enable bool) {
	if enable {
		if result == 0 {
			notify.Info(p, "gup", "All update success")
		} else {
			notify.Warn(p, "gup", "Some package can't update")
		}
	}
}

// warnGoDowngrade warns when a reinstalled binary ended up built with an older Go
// than before. gup asks the go command for at least the previous Go, so this
// happens only when GOTOOLCHAIN does not allow downloading that toolchain.
func warnGoDowngrade(pr *print.Printer, name, before, after string) {
	if !goutil.IsGoDowngrade(before, after) {
		return
	}
	pr.Warn(fmt.Sprintf("%s was rebuilt with %s, older than the %s it was built with before; "+
		"set GOTOOLCHAIN=auto so gup can download %s", name, after, before, before))
}

// updateResultStr renders the per-binary update line, using the pinned-specific
// description for a pinned package and the normal current->latest string
// otherwise.
func updateResultStr(p goutil.Package) string {
	if p.IsPinned() {
		return pinnedResultStr(p)
	}
	return currentToLatestStr(p)
}

// updatePinned installs (or keeps) a pinned package at its exact recorded
// version. It never resolves @latest/@main/@master: the only version that is
// ever installed is p.PinnedVersion. The pin locks the module version, not the
// Go build, so the package is still reinstalled (at the pinned version) when the
// installed binary was built with an older Go toolchain - unless ignoreGoUpdate
// is set, exactly like an unpinned package. It is kept only when the installed
// version matches the pin and the Go toolchain is current; otherwise it is
// reinstalled at the pinned version (which may be a downgrade). On dry-run the
// install runs into the throwaway GOBIN like every other update, so the
// kept/reinstalled outcome is still shown.
func updatePinned(deps dependencies, ctx context.Context, p goutil.Package, opts updateOpts) updateResult {
	pinnedVer := strings.TrimSpace(p.PinnedVersion)
	if pinnedVer == "" {
		// Defensive: a pinned channel without a target should be impossible because
		// config validation rejects it, but never silently fall back to @latest.
		return updateResult{
			updated: false,
			pkg:     p,
			err:     fmt.Errorf("%s: pinned package has no recorded version", p.Name),
			status:  statusError,
		}
	}

	if p.Version == nil {
		p.Version = &goutil.Version{}
	}
	p.Version.Latest = pinnedVer

	goOutdated := !opts.ignoreGoUpdate && p.GoVersion != nil && !p.IsGoUpToDate()
	if !opts.resetBuildSettings && p.PinSatisfied() && !goOutdated {
		// Hide any Go-version delta we are intentionally not acting on, so the
		// human line reads a clean "pinned <ver>" instead of a phantom rebuild.
		if p.GoVersion != nil {
			p.GoVersion.Latest = p.GoVersion.Current
		}
		return updateResult{
			updated:    false,
			pkg:        p,
			skipped:    true,
			skipReason: "pinned",
			status:     statusPinned,
		}
	}

	if p.ImportPath == "" {
		return updateResult{
			updated: false,
			pkg:     p,
			err:     fmt.Errorf("%s is not installed by 'go install' (or permission incorrect)", p.Name),
			status:  statusError,
		}
	}

	if err := installWithSelectedVersion(deps, ctx, p, opts.resetGOOS); err != nil {
		return updateResult{
			updated: false,
			pkg:     p,
			err:     fmt.Errorf("%s: %w", p.Name, err),
			status:  statusError,
		}
	}

	// The reinstalled binary now matches the pinned version. Record the Go it was
	// actually built with: the go command may have switched to a newer toolchain
	// than the local one.
	p.Version.Current = pinnedVer
	if p.GoVersion != nil {
		p.GoVersion.Current = deps.builtGoVersion(p.Name, p.GoVersion.Latest)
	}
	return updateResult{
		updated: true,
		pkg:     p,
		status:  statusUpdated,
	}
}

func installWithSelectedVersion(deps dependencies, ctx context.Context, p goutil.Package, resetGOOS string) error {
	if resetGOOS != "" {
		name := goInstallName(p.ImportPath, resetGOOS)
		if name != p.Name {
			return fmt.Errorf("cannot reset %q: go install would write %q", p.Name, name)
		}
	}
	switch goutil.NormalizeUpdateChannel(string(p.UpdateChannel)) {
	case goutil.UpdateChannelLatest:
		return deps.installLatest(ctx, p.ImportPath)
	case goutil.UpdateChannelMain:
		return deps.installMainOrMaster(ctx, p.ImportPath)
	case goutil.UpdateChannelMaster:
		return deps.installByVersion(ctx, p.ImportPath, "master")
	case goutil.UpdateChannelPinned:
		version := strings.TrimSpace(p.PinnedVersion)
		if version == "" {
			return fmt.Errorf("pinned package %s has no recorded version", p.ImportPath)
		}
		return deps.installByVersion(ctx, p.ImportPath, version)
	default:
		return deps.installLatest(ctx, p.ImportPath)
	}
}

func resolveModulePathChange(pkg goutil.Package, err error) (goutil.Package, bool) {
	declaredPath, requiredPath, ok := goutil.DetectModulePathMismatch(err)
	if !ok {
		return pkg, false
	}

	pkg.ImportPath = replaceImportPathPrefix(pkg.ImportPath, requiredPath, declaredPath)
	pkg.ModulePath = declaredPath
	return pkg, true
}

func replaceImportPathPrefix(importPath, oldModulePath, newModulePath string) string {
	switch {
	case importPath == "":
		return newModulePath
	case importPath == oldModulePath:
		return newModulePath
	case strings.HasPrefix(importPath, oldModulePath+"/"):
		return newModulePath + strings.TrimPrefix(importPath, oldModulePath)
	default:
		return importPath
	}
}

func removeOldBinaryIfRenamed(oldName, newName string) error {
	if oldName == "" || newName == "" || oldName == newName {
		return nil
	}
	if !isSafeBinaryName(oldName) || !isSafeBinaryName(newName) {
		return fmt.Errorf("refusing to remove binary with unsafe name: old=%q new=%q", oldName, newName)
	}

	goBin, err := goutil.GoBin()
	if err != nil {
		return fmt.Errorf("can't find installed binaries: %w", err)
	}

	oldBinaryPath := filepath.Join(goBin, oldName)
	if _, err := os.Stat(oldBinaryPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("can't stat old binary %s: %w", oldBinaryPath, err)
	}

	if err := os.Remove(oldBinaryPath); err != nil {
		return fmt.Errorf("can't remove old binary %s: %w", oldBinaryPath, err)
	}
	return nil
}

func binaryNameFromImportPath(importPath string) string {
	return binaryNameFromImportPathWith(importPath, runtime.GOOS, os.Getenv("GOEXE"))
}

// Go names example.com/tool/v2 after the command. Only a final /vN with N >= 2 qualifies.
var commandMajorVersion = regexp.MustCompile(`/v(?:[2-9]|[1-9][0-9]+)$`)

func goCommandName(importPath string) string {
	return filepath.Base(commandMajorVersion.ReplaceAllString(importPath, ""))
}

func goInstallName(importPath, goos string) string {
	name := goCommandName(importPath)
	if goos == goosWindows {
		return name + exeSuffix
	}
	return name
}

func binaryNameFromImportPathWith(importPath, goos, goExe string) string {
	binName := goCommandName(importPath)
	if goos == goosWindows {
		goExe = strings.TrimSpace(goExe)
		if goExe == "" {
			goExe = exeSuffix
		}
		if !strings.HasSuffix(strings.ToLower(binName), strings.ToLower(goExe)) {
			return binName + goExe
		}
	}
	return binName
}

// completePathBinaries completes the names of the binaries installed under the
// current $GOBIN (or $GOPATH/bin). Use it for the commands that act on the
// binaries gup manages by default (update, check, remove, pin, unpin).
func completePathBinaries(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	binList, err := pkgselect.BinaryPaths()
	if err != nil {
		// Completion has no channel to print an error on, so tell the shell the
		// completion failed instead of pretending no binary is installed.
		return nil, cobra.ShellCompDirectiveError
	}
	return completeBinaryNames(binList, toComplete), cobra.ShellCompDirectiveNoFileComp
}

// completeBinariesInDir completes the names of the binaries directly under dir.
// The commands that take an explicit source directory as a positional argument
// (migrate's BEFORE_PATH) must use this instead of completePathBinaries: they
// act on the binaries in that directory, which is typically NOT the current
// $GOBIN - migrating away from an old GOBIN is the whole point of the command.
func completeBinariesInDir(dir, toComplete string) ([]string, cobra.ShellCompDirective) {
	binList, err := goutil.BinaryPathList(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// A directory the user has not finished typing yet is an ordinary
			// state during completion, not a failure: offer nothing.
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return nil, cobra.ShellCompDirectiveError
	}
	return completeBinaryNames(binList, toComplete), cobra.ShellCompDirectiveNoFileComp
}

// completeBinaryNames returns the base names of binList that start with
// toComplete. Prefix matching is case-insensitive on Windows, where file names
// are, so "GO<TAB>" still finds "gopls.exe".
func completeBinaryNames(binList []string, toComplete string) []string {
	prefix := toComplete
	if runtime.GOOS == goosWindows {
		prefix = strings.ToLower(prefix)
	}
	filtered := make([]string, 0, len(binList))
	for _, b := range binList {
		name := filepath.Base(b)
		candidate := name
		if runtime.GOOS == goosWindows {
			candidate = strings.ToLower(candidate)
		}
		if prefix != "" && !strings.HasPrefix(candidate, prefix) {
			continue
		}
		filtered = append(filtered, name)
	}
	return filtered
}

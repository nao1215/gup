//nolint:paralleltest // tests change shared environment or package seams; fixture values are intentionally repeated
package cmd

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/nao1215/gup/internal/goutil"
	"github.com/nao1215/gup/internal/print"
	"github.com/spf13/cobra"
)

func Test_migrate_missingArgs(t *testing.T) {
	cmd := newMigrateCmd()
	cmd.SetArgs([]string{"only-one-path"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	err := cmd.Execute()
	if err == nil {
		t.Fatal("migrate with fewer than two paths should fail")
	}
	got := err.Error()
	for _, want := range []string{"requires BEFORE_PATH and AFTER_PATH", "gup migrate /old/gobin /new/gobin"} {
		if !strings.Contains(got, want) {
			t.Errorf("error should contain %q, got:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Usage:") {
		t.Errorf("error should be concise, not full help, got:\n%s", got)
	}
}

const (
	testImportPathXY   = "github.com/x/y"
	testImportPathTool = "github.com/example/tool"
	testBinPosixer     = "posixer"
	testShellBash      = "bash"
	testCmdCompletion  = cmdNameCompletion

	testOldModule         = "github.com/cosmtrek/air"
	testNewModule         = "github.com/air-verse/air"
	testParserJobsErr     = "parser --jobs argument error"
	testGobinEmpty        = "$GOBIN is empty"
	testNoExistDir        = "no_exist_dir"
	testBinAir            = "air"
	testGoVersion1224     = "go1.22.4"
	testGoVersionNoDwarf5 = "go1.26.0-X:nodwarf5"
	testFlagInstall       = "--install"
	testFlagDryRun        = "--dry-run"
	testFlagNotify        = "--notify"
	testFlagJobs          = "--jobs"
	testFlagFile          = "--file"
	testCmdGup            = "gup"
	testCmdList           = cmdNameList
	testCmdExport         = cmdNameExport
	testCmdImport         = cmdNameImport
	testShellFish         = "fish"
	testBinMytool         = "mytool"
	testBinMytoolExe      = "mytool.exe"
	testPkg1              = "pkg1"
	testPkg2              = "pkg2"
	testPkg3              = "pkg3"
	testPkg2Exe           = "pkg2.exe"
	testMissing           = "missing"
	testKeptTool          = "kept-tool"
	testNewTool           = "new-tool"
	testDeleteCancel      = "delete cancel"
	testNoConfigDir       = "can not make .config directory"
	testVersion123        = "v1.2.3"
	testVersionTwo        = "v2.0.0"
	testBinTool           = "tool"
	testNameOld           = "old"
	testImportExampleOld  = "example.com/old"
	testVersionZeroNine   = "v0.9.0"
	testBinPosixerExe     = "posixer.exe"
	testBinToolA          = "tool-a"
	testCmdVersion        = cmdNameVersion
	testCmdUpdate         = cmdNameUpdate
	testCmdRemove         = cmdNameRemove
	testShellZsh          = "zsh"
	testShellPowershell   = "powershell"
	testNameSuccess       = "success"
	testNameTest2         = "test2"
	testUnknown           = "unknown"
	testBinDummy          = "dummy"
	testBinGal            = "gal"
	testBinSubaru         = "subaru"
	testBinGobinOnly      = "gobin-only"
	testCmdMigrate        = cmdNameMigrate
	testCmdPin            = cmdNamePin
	testFlagTimeout       = "--timeout"
	testBinBeforeOnly     = "before-only"
	testCmdCheck          = cmdNameCheck
	testCmdUnpin          = cmdNameUnpin
	testBinNoSuch         = "no-such-binary"
	testCmdBugReport      = cmdNameBugReport
	testCmdMan            = cmdNameMan
	testCmdHelp           = "help"
)

// captureMigrateOutput runs fn with a buffer-backed printer and returns the
// captured output.
func captureMigrateOutput(t *testing.T, fn func(p *print.Printer)) string {
	t.Helper()
	p, buf := newTestPrinter()
	fn(p)
	return buf.String()
}

func Test_validateMigratePaths(t *testing.T) {
	t.Run("BEFORE_PATH does not exist", func(t *testing.T) {
		after := t.TempDir()
		err := validateMigratePaths(filepath.Join(t.TempDir(), "missing"), after, false)
		if err == nil {
			t.Fatal("expected error for missing BEFORE_PATH")
		}
	})

	t.Run("BEFORE_PATH is a file", func(t *testing.T) {
		dir := t.TempDir()
		file := filepath.Join(dir, "file")
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := validateMigratePaths(file, t.TempDir(), false); err == nil {
			t.Fatal("expected error when BEFORE_PATH is a file")
		}
	})

	t.Run("same directory is rejected", func(t *testing.T) {
		dir := t.TempDir()
		if err := validateMigratePaths(dir, dir, false); err == nil {
			t.Fatal("expected error when BEFORE_PATH == AFTER_PATH")
		}
	})

	t.Run("same directory via relative path is rejected", func(t *testing.T) {
		dir := t.TempDir()
		rel := filepath.Join(dir, "sub", "..")
		if err := validateMigratePaths(dir, rel, false); err == nil {
			t.Fatal("expected error when paths resolve to the same directory")
		}
	})

	t.Run("same-directory failure does not create intermediate dirs", func(t *testing.T) {
		before := t.TempDir()
		parent := filepath.Dir(before)
		base := filepath.Base(before)
		midName := "should-not-be-created"
		// Build an uncleaned path that resolves (via filepath.Abs) to BEFORE,
		// e.g. /tmp/before/../before, going through a non-existent segment.
		after := strings.Join([]string{parent, midName, "..", base}, string(os.PathSeparator))

		if err := validateMigratePaths(before, after, false); err == nil {
			t.Fatal("expected error when AFTER_PATH resolves to BEFORE_PATH")
		}
		if _, err := os.Stat(filepath.Join(parent, midName)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("validation failure must not create %q", filepath.Join(parent, midName))
		}
	})

	t.Run("AFTER_PATH is a file", func(t *testing.T) {
		before := t.TempDir()
		afterFile := filepath.Join(t.TempDir(), "after")
		if err := os.WriteFile(afterFile, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := validateMigratePaths(before, afterFile, false); err == nil {
			t.Fatal("expected error when AFTER_PATH is a file")
		}
	})

	t.Run("AFTER_PATH is auto-created", func(t *testing.T) {
		before := t.TempDir()
		after := filepath.Join(t.TempDir(), "new", "gobin")
		if err := validateMigratePaths(before, after, false); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		info, err := os.Stat(after)
		if err != nil {
			t.Fatalf("AFTER_PATH was not created: %v", err)
		}
		if !info.IsDir() {
			t.Fatal("AFTER_PATH is not a directory")
		}
	})

	t.Run("AFTER_PATH is not created in dry-run", func(t *testing.T) {
		before := t.TempDir()
		after := filepath.Join(t.TempDir(), "dryrun", "gobin")
		if err := validateMigratePaths(before, after, true); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, err := os.Stat(after); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("AFTER_PATH should not be created during dry-run")
		}
	})

	// Reproduces the dry-run validation gap: a real migrate creates AFTER_PATH
	// with os.MkdirAll and fails when it can't (e.g. the parent directory is not
	// writable). dry-run skipped that step entirely and reported success, so the
	// dry-run promised a migration that the real run could never perform.
	t.Run("dry-run fails when AFTER_PATH cannot be created", func(t *testing.T) {
		if runtime.GOOS == goosWindows {
			t.Skip("POSIX directory permission semantics are required")
		}
		if os.Geteuid() == 0 {
			t.Skip("root bypasses directory write permissions")
		}
		before := t.TempDir()
		parent := t.TempDir()
		if err := os.Chmod(parent, 0o555); err != nil { //nolint:gosec // a read-only (but traversable) directory is the condition under test
			t.Fatal(err)
		}
		// Restore write permission so t.TempDir cleanup can remove it.
		t.Cleanup(func() {
			if err := os.Chmod(parent, 0o755); err != nil { //nolint:gosec // restore traversal permissions on the test directory
				t.Error(err)
			}
		})

		after := filepath.Join(parent, "gobin")
		if err := validateMigratePaths(before, after, true); err == nil {
			t.Fatal("dry-run should fail when AFTER_PATH cannot be created")
		}
		// The probe must not leave the destination behind.
		if _, err := os.Stat(after); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("AFTER_PATH must not be created during dry-run validation")
		}
	})
}

func Test_resolveMigrateVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		pkg         goutil.Package
		wantVersion string
		wantSkip    bool
	}{
		{
			name:        "regular version",
			pkg:         goutil.Package{ImportPath: testImportPathXY, Version: &goutil.Version{Current: testVersion123}},
			wantVersion: testVersion123,
			wantSkip:    false,
		},
		{
			name:     "empty import path",
			pkg:      goutil.Package{ImportPath: "", Version: &goutil.Version{Current: testVersionOne}},
			wantSkip: true,
		},
		{
			name:     commandLineArguments,
			pkg:      goutil.Package{ImportPath: commandLineArguments, Version: &goutil.Version{Current: testVersionOne}},
			wantSkip: true,
		},
		{
			name:     "empty version",
			pkg:      goutil.Package{ImportPath: testImportPathXY, Version: &goutil.Version{Current: "  "}},
			wantSkip: true,
		},
		{
			name:     "nil version pointer",
			pkg:      goutil.Package{ImportPath: testImportPathXY},
			wantSkip: true,
		},
		{
			name:     develVersion,
			pkg:      goutil.Package{ImportPath: testImportPathXY, Version: &goutil.Version{Current: develVersion}},
			wantSkip: true,
		},
		{
			name:     "devel with parentheses",
			pkg:      goutil.Package{ImportPath: testImportPathXY, Version: &goutil.Version{Current: develVersionParen}},
			wantSkip: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gotVersion, gotSkip, _ := resolveMigrateVersion(tt.pkg)
			if gotSkip != tt.wantSkip {
				t.Fatalf("resolveMigrateVersion() skip = %v, want %v", gotSkip, tt.wantSkip)
			}
			if !tt.wantSkip && gotVersion != tt.wantVersion {
				t.Fatalf("resolveMigrateVersion() version = %q, want %q", gotVersion, tt.wantVersion)
			}
		})
	}
}

func Test_migratePackages_install(t *testing.T) {
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())

	original := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = original })

	type call struct {
		importPath string
		version    string
	}
	var calls []call
	installByVersionMigrateCtx = func(_ context.Context, importPath, version string) error {
		calls = append(calls, call{importPath, version})
		return nil
	}

	pkgs := []goutil.Package{
		{Name: testBinTool, ImportPath: testImportPathTool, Version: &goutil.Version{Current: testVersion123}},
	}

	out := captureMigrateOutput(t, func(p *print.Printer) {
		if got := migratePackages(p, pkgs, after, false, false, 1, false, 0); got != 0 {
			t.Fatalf("migratePackages() = %d, want 0", got)
		}
	})

	if len(calls) != 1 {
		t.Fatalf("installer called %d times, want 1 (output: %s)", len(calls), out)
	}
	if calls[0].importPath != testImportPathTool || calls[0].version != testVersion123 {
		t.Fatalf("installed %q@%q, want exact reinstall", calls[0].importPath, calls[0].version)
	}
}

// Test_migratePackages_renameCarriesBuildFlags pins #579 on migrate's rename
// retry: the recorded flags reach both the first install and the retry under
// the new import path.
func Test_migratePackages_renameCarriesBuildFlags(t *testing.T) {
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())

	original := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = original })

	var calls []string
	var flags [][]string
	installByVersionMigrateCtx = func(ctx context.Context, importPath, _ string) error {
		calls = append(calls, importPath)
		flags = append(flags, goutil.InheritedFlags(ctx, importPath))
		if len(calls) == 1 {
			return modulePathMismatchErr(testOldModule, testNewModule)
		}
		return nil
	}

	pkgs := []goutil.Package{{
		Name:       testBinAir,
		ImportPath: testOldModule,
		ModulePath: testOldModule,
		Version:    &goutil.Version{Current: testVersion123},
		Inherited:  renameTestBuild(t, testOldModule),
	}}
	out := captureMigrateOutput(t, func(p *print.Printer) {
		if got := migratePackages(p, pkgs, after, false, false, 1, false, 0); got != 0 {
			t.Fatalf("migratePackages() = %d, want 0", got)
		}
	})

	if diff := cmp.Diff([]string{testOldModule, testNewModule}, calls); diff != "" {
		t.Fatalf("install calls mismatch (-want +got):\n%s\noutput: %s", diff, out)
	}
	if diff := cmp.Diff([][]string{{renameTestTags}, {renameTestTags}}, flags); diff != "" {
		t.Errorf("flags per install mismatch (-want +got):\n%s", diff)
	}
}

func Test_migratePackages_addOnlySkip(t *testing.T) {
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())
	// Simulate a binary that already exists in AFTER_PATH. Use the same name
	// migrate would produce (with the platform-specific suffix on Windows).
	existing := binaryNameFromImportPath(testImportPathTool)
	if err := os.WriteFile(filepath.Join(after, existing), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	original := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = original })

	called := false
	installByVersionMigrateCtx = func(context.Context, string, string) error {
		called = true
		return nil
	}

	pkgs := []goutil.Package{
		{Name: testBinTool, ImportPath: testImportPathTool, Version: &goutil.Version{Current: testVersion123}},
	}

	out := captureMigrateOutput(t, func(p *print.Printer) {
		if got := migratePackages(p, pkgs, after, false, false, 1, false, 0); got != 0 {
			t.Fatalf("migratePackages() = %d, want 0", got)
		}
	})

	if called {
		t.Fatal("installer should not run for an existing binary without --force")
	}
	if !strings.Contains(out, "skip") {
		t.Fatalf("expected skip message, got: %s", out)
	}
}

func Test_migratePackages_force(t *testing.T) {
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())
	existing := binaryNameFromImportPath(testImportPathTool)
	if err := os.WriteFile(filepath.Join(after, existing), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	original := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = original })

	called := false
	installByVersionMigrateCtx = func(context.Context, string, string) error {
		called = true
		return nil
	}

	pkgs := []goutil.Package{
		{Name: testBinTool, ImportPath: testImportPathTool, Version: &goutil.Version{Current: testVersion123}},
	}

	captureMigrateOutput(t, func(p *print.Printer) {
		if got := migratePackages(p, pkgs, after, false, false, 1, true, 0); got != 0 {
			t.Fatalf("migratePackages() = %d, want 0", got)
		}
	})

	if !called {
		t.Fatal("installer should run for an existing binary when --force is set")
	}
}

func Test_migratePackages_dryRun(t *testing.T) {
	after := t.TempDir()

	original := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = original })

	called := false
	installByVersionMigrateCtx = func(context.Context, string, string) error {
		called = true
		return nil
	}

	pkgs := []goutil.Package{
		{Name: testBinTool, ImportPath: testImportPathTool, Version: &goutil.Version{Current: testVersion123}},
	}

	captureMigrateOutput(t, func(p *print.Printer) {
		if got := migratePackages(p, pkgs, after, true, false, 1, false, 0); got != 0 {
			t.Fatalf("migratePackages() dry-run = %d, want 0", got)
		}
	})

	if called {
		t.Fatal("installer must not run during dry-run")
	}
}

func Test_migratePackages_skipDevelAndUnknown(t *testing.T) {
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())

	original := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = original })

	called := 0
	installByVersionMigrateCtx = func(context.Context, string, string) error {
		called++
		return nil
	}

	pkgs := []goutil.Package{
		{Name: "devbin", ImportPath: "github.com/example/dev", Version: &goutil.Version{Current: develVersionParen}},
		{Name: "noimport", ImportPath: "", Version: &goutil.Version{Current: testVersionOne}},
		{Name: "good", ImportPath: "github.com/example/good", Version: &goutil.Version{Current: testVersionOne}},
	}

	captureMigrateOutput(t, func(p *print.Printer) {
		if got := migratePackages(p, pkgs, after, false, false, 2, false, 0); got != 0 {
			t.Fatalf("migratePackages() = %d, want 0", got)
		}
	})

	if called != 1 {
		t.Fatalf("installer called %d times, want 1 (only the good package)", called)
	}
}

func Test_migratePackages_modulePathMismatchRetry(t *testing.T) {
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())

	original := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = original })

	var installedPaths []string
	installByVersionMigrateCtx = func(_ context.Context, importPath, _ string) error {
		installedPaths = append(installedPaths, importPath)
		if importPath == "github.com/old/mod/cmd/tool" {
			return errors.New("go install: module declares its path as: github.com/new/mod\n\tbut was required as: github.com/old/mod")
		}
		return nil
	}

	pkgs := []goutil.Package{
		{
			Name:       testBinTool,
			ImportPath: "github.com/old/mod/cmd/tool",
			ModulePath: "github.com/old/mod",
			Version:    &goutil.Version{Current: testVersionOne},
		},
	}

	captureMigrateOutput(t, func(p *print.Printer) {
		if got := migratePackages(p, pkgs, after, false, false, 1, false, 0); got != 0 {
			t.Fatalf("migratePackages() = %d, want 0", got)
		}
	})

	if len(installedPaths) != 2 {
		t.Fatalf("installer called %d times, want 2 (initial + retry): %v", len(installedPaths), installedPaths)
	}
	if installedPaths[1] != "github.com/new/mod/cmd/tool" {
		t.Fatalf("retry import path = %q, want github.com/new/mod/cmd/tool", installedPaths[1])
	}
}

func Test_migratePackages_installError(t *testing.T) {
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())

	original := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = original })

	installByVersionMigrateCtx = func(context.Context, string, string) error {
		return errors.New("install failed")
	}

	pkgs := []goutil.Package{
		{Name: testBinTool, ImportPath: testImportPathTool, Version: &goutil.Version{Current: testVersionOne}},
	}

	captureMigrateOutput(t, func(p *print.Printer) {
		if got := migratePackages(p, pkgs, after, false, false, 1, false, 0); got != 1 {
			t.Fatalf("migratePackages() = %d, want 1 on install error", got)
		}
	})
}

func Test_migratePackages_jobsBoundary(t *testing.T) {
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())

	original := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = original })

	installByVersionMigrateCtx = func(context.Context, string, string) error { return nil }

	pkgs := []goutil.Package{
		{Name: "a", ImportPath: "github.com/example/a", Version: &goutil.Version{Current: testVersionOne}},
		{Name: "b", ImportPath: "github.com/example/b", Version: &goutil.Version{Current: testVersionOne}},
	}

	for _, jobs := range []int{-1, 0, 1, 100} {
		captureMigrateOutput(t, func(p *print.Printer) {
			if got := migratePackages(p, pkgs, after, false, false, jobs, false, 0); got != 0 {
				t.Fatalf("migratePackages(jobs=%d) = %d, want 0", jobs, got)
			}
		})
	}
}

func Test_runMigrate_filterByBinary(t *testing.T) {
	before := filepath.Join("testdata", "check_success")
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())

	original := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = original })

	var installed []string
	installByVersionMigrateCtx = func(_ context.Context, importPath, _ string) error {
		installed = append(installed, importPath)
		return nil
	}

	cmd := newMigrateCmd()
	captureMigrateOutput(t, func(p *print.Printer) {
		if got := runMigrate(p, cmd, []string{before, after, testBinPosixer}); got != 0 {
			t.Fatalf("runMigrate() = %d, want 0", got)
		}
	})

	if len(installed) != 1 {
		t.Fatalf("installed %d packages, want only posixer: %v", len(installed), installed)
	}
	if installed[0] != "github.com/nao1215/posixer" {
		t.Fatalf("installed %q, want github.com/nao1215/posixer", installed[0])
	}
}

func Test_runMigrate_missingTargetWarning(t *testing.T) {
	before := filepath.Join("testdata", "check_success")
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())

	original := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = original })

	var installed []string
	installByVersionMigrateCtx = func(_ context.Context, importPath, _ string) error {
		installed = append(installed, importPath)
		return nil
	}

	cmd := newMigrateCmd()
	out := captureMigrateOutput(t, func(p *print.Printer) {
		// "posixer" exists in testdata; "doesnotexist" does not.
		if got := runMigrate(p, cmd, []string{before, after, testBinPosixer, "doesnotexist"}); got != 0 {
			t.Fatalf("runMigrate() = %d, want 0", got)
		}
	})

	if len(installed) != 1 {
		t.Fatalf("installed %d packages, want only posixer: %v", len(installed), installed)
	}
	if !strings.Contains(out, "doesnotexist") {
		t.Fatalf("expected a missing-target warning for 'doesnotexist', got: %s", out)
	}
}

func Test_runMigrate_allTargetsMissingWarns(t *testing.T) {
	before := filepath.Join("testdata", "check_success")
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())

	cmd := newMigrateCmd()
	out := captureMigrateOutput(t, func(p *print.Printer) {
		if got := runMigrate(p, cmd, []string{before, after, "nope1", "nope2"}); got != 1 {
			t.Fatalf("runMigrate() = %d, want 1 when no requested binary exists", got)
		}
	})

	if !strings.Contains(out, "nope1") || !strings.Contains(out, "nope2") {
		t.Fatalf("expected warnings for each missing target, got: %s", out)
	}
}

func Test_runMigrate_presentButUnreadableNotWarned(t *testing.T) {
	before := filepath.Join("testdata", "check_fail")
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())

	cmd := newMigrateCmd()
	out := captureMigrateOutput(t, func(p *print.Printer) {
		// "dummy" exists on disk under check_fail but its build info can't be
		// read, so it never becomes a managed package. The missing check must
		// key off binary paths, not resolved packages, so naming it yields no
		// "not found" warning. This mirrors pkgselect.MissingTargets.
		//
		// Pin the exit code and reason too: the run must fail because there is
		// nothing migratable (the binary is present but unmanageable), NOT
		// because the target was mislabeled as missing. Asserting only the
		// absence of a warning would let a different failure mode slip in here.
		if got := runMigrate(p, cmd, []string{before, after, testBinDummy}); got != 1 {
			t.Fatalf("runMigrate() = %d, want 1 (nothing migratable)", got)
		}
	})

	if strings.Contains(out, "not found") {
		t.Fatalf("present-but-unreadable binary must not be warned as not found, got: %s", out)
	}
	if !strings.Contains(out, "no go-install binary to migrate") {
		t.Fatalf("expected the 'nothing migratable' error, got: %s", out)
	}
}

func Test_runMigrate_missingTargetTrimAndDedup(t *testing.T) {
	before := filepath.Join("testdata", "check_success")
	after := t.TempDir()
	t.Setenv("GOBIN", t.TempDir())

	original := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = original })
	installByVersionMigrateCtx = func(context.Context, string, string) error { return nil }

	cmd := newMigrateCmd()
	out := captureMigrateOutput(t, func(p *print.Printer) {
		// A padded target and its duplicate must collapse to a single warning
		// showing the trimmed name.
		if got := runMigrate(p, cmd, []string{before, after, testBinPosixer, "  ghost  ", "ghost"}); got != 0 {
			t.Fatalf("runMigrate() = %d, want 0", got)
		}
	})

	if c := strings.Count(out, "not found 'ghost'"); c != 1 {
		t.Fatalf("expected exactly one trimmed 'ghost' warning, got %d: %s", c, out)
	}
}

func Test_runMigrate_sameDirError(t *testing.T) {
	dir := t.TempDir()
	cmd := newMigrateCmd()
	out := captureMigrateOutput(t, func(p *print.Printer) {
		if got := runMigrate(p, cmd, []string{dir, dir}); got != 1 {
			t.Fatalf("runMigrate() = %d, want 1 for same directory", got)
		}
	})
	if !strings.Contains(out, "same directory") {
		t.Fatalf("expected 'same directory' error, got: %s", out)
	}
}

func Test_runMigrate_beforeNotFound(t *testing.T) {
	cmd := newMigrateCmd()
	captureMigrateOutput(t, func(p *print.Printer) {
		if got := runMigrate(p, cmd, []string{filepath.Join(t.TempDir(), "missing"), t.TempDir()}); got != 1 {
			t.Fatalf("runMigrate() = %d, want 1 for missing BEFORE_PATH", got)
		}
	})
}

func Test_binaryExistsInDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "exists"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !binaryExistsInDir(dir, "exists") {
		t.Fatal("expected existing binary to be detected")
	}
	if binaryExistsInDir(dir, "missing") {
		t.Fatal("missing binary should not be detected")
	}
	if binaryExistsInDir(dir, "") {
		t.Fatal("empty name should not be detected")
	}
}

// TestWithGoBin_restoresUnsetState covers withGoBin's branch that unsets GOBIN
// again when it was not present before.
//
//nolint:paralleltest // mutates the GOBIN environment variable
func TestWithGoBin_restoresUnsetState(t *testing.T) {
	if err := os.Unsetenv("GOBIN"); err != nil {
		t.Error(err)
	}
	t.Cleanup(func() {
		if err := os.Unsetenv("GOBIN"); err != nil {
			t.Error(err)
		}
	})
	dir := t.TempDir()
	restore, err := withGoBin(dir)
	if err != nil {
		t.Fatalf("withGoBin() err = %v", err)
	}
	if got := os.Getenv("GOBIN"); got != dir {
		t.Fatalf("GOBIN = %q, want %q", got, dir)
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if _, ok := os.LookupEnv("GOBIN"); ok {
		t.Fatal("GOBIN should be unset again after restore")
	}
}

// TestMigratePackages_modulePathRetryFailure covers the branch that retries the
// install at a renamed module path and still surfaces an error when the retry
// itself fails.
//
//nolint:paralleltest // mutates package-level installByVersionMigrateCtx and GOBIN
func TestMigratePackages_modulePathRetryFailure(t *testing.T) {
	t.Setenv("GOBIN", t.TempDir())
	orig := installByVersionMigrateCtx
	t.Cleanup(func() { installByVersionMigrateCtx = orig })

	calls := 0
	installByVersionMigrateCtx = func(context.Context, string, string) error {
		calls++
		if calls == 1 {
			// A module-path-mismatch error triggers the rename+retry path.
			return errors.New("module declares its path as: example.com/new\n\tbut was required as: example.com/old")
		}
		return errors.New("retry still broken")
	}

	pkgs := []goutil.Package{{Name: testNameOld, ImportPath: testImportExampleOld, Version: &goutil.Version{Current: testVersionOne}}}
	code := migratePackages(discardPrinter(), pkgs, t.TempDir(), false, false, 1, true, 0)
	if code == 0 {
		t.Fatal("migratePackages() exit = 0, want non-zero after retry failure")
	}
	if calls != 2 {
		t.Fatalf("install attempts = %d, want 2 (initial + retry)", calls)
	}
}

// TestValidateMigratePaths_mkdirAfterPathFailure covers the branch that reports
// a failure to create AFTER_PATH when its parent is a regular file.
//
//nolint:paralleltest // filesystem-only
func TestValidateMigratePaths_mkdirAfterPathFailure(t *testing.T) {
	before := t.TempDir()
	fileParent := filepath.Join(t.TempDir(), "afile")
	if err := os.WriteFile(fileParent, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	after := filepath.Join(fileParent, "sub") // parent is a file, MkdirAll must fail
	if err := validateMigratePaths(before, after, false); err == nil {
		t.Fatal("validateMigratePaths() err = nil, want create failure")
	}
}

// TestValidateMigratePaths_dryRunUncreatableAfterPath covers the dry-run branch
// that reports AFTER_PATH can not be created because an ancestor is not a
// directory, without touching the filesystem.
//
//nolint:paralleltest // filesystem-only
func TestValidateMigratePaths_dryRunUncreatableAfterPath(t *testing.T) {
	before := t.TempDir()
	fileParent := filepath.Join(t.TempDir(), "afile")
	if err := os.WriteFile(fileParent, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	after := filepath.Join(fileParent, "sub")
	if err := validateMigratePaths(before, after, true); err == nil {
		t.Fatal("validateMigratePaths() dry-run err = nil, want uncreatable AFTER_PATH")
	}
}

// TestValidateMigratePaths_symlinkedSameDir covers the branch that rejects an
// AFTER_PATH which is a symlink resolving to BEFORE_PATH.
//
//nolint:paralleltest // filesystem-only
func TestValidateMigratePaths_symlinkedSameDir(t *testing.T) {
	before := t.TempDir()
	after := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(before, after); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := validateMigratePaths(before, after, false); err == nil {
		t.Fatal("validateMigratePaths() err = nil, want same-directory rejection")
	}
}

// Test_completeMigrateArgs pins migrate's staged argument completion: BEFORE_PATH
// and AFTER_PATH complete as directories, and the optional BINARY arguments come
// from the BEFORE_PATH the user typed - not from $GOBIN, which migrate never
// reads.
func Test_completeMigrateArgs(t *testing.T) {
	gobin := helper_makeBinaries(t, testBinGobinOnly)
	t.Setenv("GOBIN", gobin)
	before := helper_makeBinaries(t, testBinGal, testBinSubaru)
	after := t.TempDir()

	tests := []struct {
		name          string
		args          []string
		toComplete    string
		want          []string
		wantDirective cobra.ShellCompDirective
	}{
		{
			name:          "BEFORE_PATH completes directories",
			args:          []string{},
			wantDirective: cobra.ShellCompDirectiveFilterDirs,
		},
		{
			name:          "AFTER_PATH completes directories",
			args:          []string{before},
			wantDirective: cobra.ShellCompDirectiveFilterDirs,
		},
		{
			name:          "BINARY completes the binaries under BEFORE_PATH",
			args:          []string{before, after},
			want:          []string{testBinGal, testBinSubaru},
			wantDirective: cobra.ShellCompDirectiveNoFileComp,
		},
		{
			name:          "BINARY honors the typed prefix",
			args:          []string{before, after},
			toComplete:    "g",
			want:          []string{testBinGal},
			wantDirective: cobra.ShellCompDirectiveNoFileComp,
		},
		{
			name:          "further BINARY arguments keep completing BEFORE_PATH",
			args:          []string{before, after, testBinGal},
			want:          []string{testBinGal, testBinSubaru},
			wantDirective: cobra.ShellCompDirectiveNoFileComp,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, directive := completeMigrateArgs(nil, tt.args, tt.toComplete)
			if directive != tt.wantDirective {
				t.Errorf("directive = %v, want %v", directive, tt.wantDirective)
			}
			if diff := cmp.Diff(tt.want, got, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("completions mismatch (-want +got):\n%s", diff)
			}
			for _, name := range got {
				if name == testBinGobinOnly {
					t.Error("completion offered a $GOBIN binary that is absent from BEFORE_PATH")
				}
			}
		})
	}
}

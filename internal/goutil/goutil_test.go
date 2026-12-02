//nolint:paralleltest,goconst // tests change shared environment or package seams; fixture values are intentionally repeated
package goutil

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/nao1215/gup/internal/print"
)

// ============================================================================
//  Functions (Methods follow)
// ============================================================================

func TestBinaryPathList_non_existing_path(t *testing.T) {
	dummyPath := filepath.Join("non", "existing", "path")
	list, err := BinaryPathList(filepath.Clean(dummyPath))

	// Require to be error
	if err == nil {
		t.Fatalf("non-existing path should return error. got: nil")
	}

	// Assert to be nil
	if list != nil {
		t.Errorf("it should return nil on error. got: %v", list)
	}

	// Assert to contain expected error msg
	wantContain := dummyPath
	got := err.Error()
	if !strings.Contains(got, wantContain) {
		t.Errorf("it should return error with message '%v'. got: %v", wantContain, got)
	}
}

// Unit test for [BUG Report] Ignore .DS_Store files on macOS #81
// https://github.com/nao1215/gup/issues/81
func TestBinaryPathList_exclusion(t *testing.T) {
	dummyPath := "testdata"
	got, err := BinaryPathList(filepath.Clean(dummyPath))
	if err != nil {
		t.Fatal(err)
	}

	want := []string{filepath.Join(dummyPath, "normal.txt")}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("value is mismatch (-want +got):\n%s", diff)
	}
}

func TestGetLatestVer_unknown_module(t *testing.T) {
	out, err := GetLatestVer(".")

	// Require to be error
	if err == nil {
		t.Fatalf("GetLatestVer() should return error. got: nil")
	}

	// Assert to be empty
	if out != "" {
		t.Errorf("GetLatestVer() should return empty string on error. got: %v", out)
	}
}

func TestGetVerWithContext_unknown_module(t *testing.T) {
	out, err := GetVerWithContext(context.Background(), ".", "master")

	// Require to be error
	if err == nil {
		t.Fatalf("GetVerWithContext() should return error. got: nil")
	}

	// Assert to be empty
	if out != "" {
		t.Errorf("GetVerWithContext() should return empty string on error. got: %v", out)
	}
}

func TestGetVerWithContext_golden(t *testing.T) {
	// Mock the `go` to `echo` command so that the command succeeds and the
	// requested ref is echoed back as the resolved version.
	withGoExecutable(t, "echo")

	out, err := GetVerWithContext(context.Background(), "github.com/nao1215/gup", "master")
	if err != nil {
		t.Fatalf("GetVerWithContext() should not return error. got: %v", err)
	}
	if !strings.Contains(out, "github.com/nao1215/gup@master") {
		t.Errorf("GetVerWithContext() should query the @master ref. got: %v", out)
	}
}

func TestDetectModulePathMismatch(t *testing.T) {
	tests := []struct {
		name         string
		err          error
		wantDeclared string
		wantRequired string
		wantOK       bool
	}{
		{
			name: "detect mismatch",
			err: errors.New(`go: github.com/cosmtrek/air@latest: version constraints conflict:
	github.com/cosmtrek/air@v1.52.2: parsing go.mod:
	module declares its path as: github.com/air-verse/air
	        but was required as: github.com/cosmtrek/air`),
			wantDeclared: "github.com/air-verse/air",
			wantRequired: "github.com/cosmtrek/air",
			wantOK:       true,
		},
		{
			name:         "nil error",
			err:          nil,
			wantDeclared: "",
			wantRequired: "",
			wantOK:       false,
		},
		{
			name:         "not mismatch",
			err:          errors.New("some other error"),
			wantDeclared: "",
			wantRequired: "",
			wantOK:       false,
		},
		{
			name: "same path is not mismatch",
			err: errors.New(`module declares its path as: github.com/example/tool
but was required as: github.com/example/tool`),
			wantDeclared: "",
			wantRequired: "",
			wantOK:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			declared, required, ok := DetectModulePathMismatch(tt.err)
			if ok != tt.wantOK {
				t.Fatalf("DetectModulePathMismatch() ok = %v, want %v", ok, tt.wantOK)
			}
			if declared != tt.wantDeclared {
				t.Errorf("declared path = %q, want %q", declared, tt.wantDeclared)
			}
			if required != tt.wantRequired {
				t.Errorf("required path = %q, want %q", required, tt.wantRequired)
			}
		})
	}
}

func TestGetPackageInformation_unknown_module(t *testing.T) {
	// Capture output via a buffer-backed Printer.
	var tmpBuff bytes.Buffer
	p := print.New(&tmpBuff, &tmpBuff)

	result, _ := GetPackageInformation(p, []string{"unknown-module"})

	// Require to be empty
	if len(result) != 0 {
		t.Fatalf("GetPackageInformation() should return empty Package slice on error. got: %v", result)
	}

	// Assert to contain the expected error message
	wantContain := "could not read Go build info"
	got := tmpBuff.String()
	if !strings.Contains(got, wantContain) {
		t.Errorf("it should print error message '%v'. got: %v", wantContain, got)
	}
}

// TestGetPackageInformation_goVersionFailure verifies the fix for issue #296:
// when "go version" cannot be read, GetPackageInformation reports that the Go
// version is unavailable (second return value false) and warns exactly once,
// instead of silently stamping "unknown" and forcing every binary to reinstall.
// TestGetPackageInformationWithoutGoVersion_readsBuiltGo pins that skipping the
// "go version" subprocess still reads the Go each binary was built with, which
// migrate uses as the toolchain floor.
func TestGetPackageInformationWithoutGoVersion_readsBuiltGo(t *testing.T) {
	withGoExecutable(t, "gup-nonexistent-go-command-for-test")

	nameDir, nameBin := "check_success", "gal"
	if runtime.GOOS == "windows" {
		nameDir, nameBin = "check_success_for_windows", "gal.exe"
	}
	pathBin := filepath.Join("..", "cmd", "testdata", nameDir, nameBin)

	pkgs := GetPackageInformationWithoutGoVersion(print.New(&bytes.Buffer{}, &bytes.Buffer{}), []string{pathBin})
	if len(pkgs) != 1 {
		t.Fatalf("GetPackageInformationWithoutGoVersion() returned %d packages, want 1", len(pkgs))
	}
	if got := pkgs[0].GoVersion.Current; got != galBuiltGo {
		t.Errorf("GoVersion.Current = %q, want the Go the binary was built with (go1.18)", got)
	}
	if got := pkgs[0].GoVersion.Latest; got != unknown {
		t.Errorf("GoVersion.Latest = %q, want %q without the go version subprocess", got, unknown)
	}
}

func TestGetPackageInformation_goVersionFailure(t *testing.T) {
	// Point the go command at a binary that does not exist so "go version"
	// fails on every OS (unlike "false", which is absent on Windows).
	withGoExecutable(t, "gup-nonexistent-go-command-for-test")

	buf := &bytes.Buffer{}
	printer := print.New(buf, buf)

	nameDir := "check_success"
	nameBin := "gal"
	if runtime.GOOS == "windows" {
		nameDir = "check_success_for_windows"
		nameBin = "gal.exe"
	}
	pathBin := filepath.Join("..", "cmd", "testdata", nameDir, nameBin)

	pkgs, goVersionAvailable := GetPackageInformation(printer, []string{pathBin})

	// The Go-version detection failure is reported, not swallowed.
	if goVersionAvailable {
		t.Error("goVersionAvailable should be false when 'go version' fails")
	}
	// Packages are still returned so module-version checks can proceed.
	if len(pkgs) != 1 {
		t.Fatalf("GetPackageInformation() returned %d packages, want 1", len(pkgs))
	}
	// Exactly one warning explains why the Go-version comparison was skipped.
	if c := strings.Count(buf.String(), "skipping Go-version comparison"); c != 1 {
		t.Errorf("want exactly one Go-version warning, got %d: %q", c, buf.String())
	}

	// Acceptance criterion (1): an otherwise up-to-date binary must not be
	// flagged for update. Without the fix, the Go version is "unknown" so
	// IsGoUpToDate() is false and, with ignore-go-update off, the Go-version
	// term would force a reinstall. The fix makes callers treat a detection
	// failure as ignore-go-update, which disables that term.
	p := pkgs[0]
	p.Version.Latest = p.Version.Current // module side is up-to-date
	if p.IsGoUpToDate() {
		t.Fatal("precondition: IsGoUpToDate() should be false when the Go version is unknown")
	}
	ignoreGoUpdate := !goVersionAvailable
	if goVersionForcesUpdate := !ignoreGoUpdate && !p.IsGoUpToDate(); goVersionForcesUpdate {
		t.Error("Go-version comparison must be disabled on detection failure so it cannot force a reinstall")
	}
}

func TestGetPackageVersion_golden(t *testing.T) {
	// Backaup and defer restore
	oldKeyGoBin := keyGoBin
	defer func() {
		keyGoBin = oldKeyGoBin
	}()

	// Prepare the path of go binary module for testing
	nameDirCheckSuccess := "check_success"
	nameFileBin := "gal"
	want := "v1.1.1"

	if runtime.GOOS == "windows" {
		nameDirCheckSuccess = "check_success_for_windows"
		nameFileBin = "gal.exe"
		want = "(devel)"
	}

	pathDirBin := filepath.Join("..", "cmd", "testdata", nameDirCheckSuccess)

	// Mock the search directory path of go module binaries
	t.Setenv("GOBINTMP", pathDirBin)
	keyGoBin = "GOBINTMP"

	// Get the package version of specified module
	got := GetPackageVersion(nameFileBin)

	// Require to get the expected version of go module binary
	if want != got {
		t.Fatalf("GetPackageVersion() should return %v. got: %v", want, got)
	}

	// The Go version comes from the same build information.
	gotGo, err := GetPackageGoVersion(nameFileBin)
	if err != nil {
		t.Fatalf("GetPackageGoVersion() unexpected error: %v", err)
	}
	if gotGo != galBuiltGo {
		t.Errorf("GetPackageGoVersion() = %q, want %q", gotGo, galBuiltGo)
	}
	if _, err := GetPackageGoVersion("no-such-binary"); err == nil {
		t.Error("GetPackageGoVersion() of a missing binary must fail")
	}
}

func TestGetPackageVersion_getting_error_from_gobin(t *testing.T) {
	// Set env variable to temporary value and defer restore on Cleanup
	t.Setenv("GOBIN", "")
	t.Setenv("GOPATH", "")

	// Backup and defer restore
	oldKeyGoPath := keyGoPath
	defer func() {
		keyGoPath = oldKeyGoPath
	}()

	// Mock the value
	keyGoPath = t.Name()

	// Setting GOBIN, GOPATH and build.Default.GOPATH to empty string
	// should be an error internally and return "unknown" as a version.
	got := GetPackageVersion(".")

	want := "unknown"
	if want != got {
		t.Errorf("GetPackageVersion() should return %v. got: %v", want, got)
	}
}

func TestGetPackageVersion_package_has_no_version_info(t *testing.T) {
	t.Setenv(keyGoBin, filepath.Join(t.TempDir(), "bin"))
	t.Setenv(keyGoPath, "")

	// Mock the `go` to `echo` command to print instead of executing.
	// This will succeed executing via `exec.Command` but the output will not
	// contain package version as expected. Thus, it will return "unknown" as
	// a result.
	withGoExecutable(t, "echo")

	want := "unknown"
	got := GetPackageVersion("go")
	if want != got {
		t.Errorf("GetPackageVersion() should return %v. got: %v", want, got)
	}
}

func TestGoBin_gobin_and_gopath_is_empty(t *testing.T) {
	// Set env variable to temporary value and defer restore on Cleanup
	t.Setenv("GOBIN", "")
	t.Setenv("GOPATH", "")

	// Backup and defer restore
	oldKeyGoPath := keyGoPath
	defer func() {
		keyGoPath = oldKeyGoPath
	}()

	// Mock the value
	keyGoPath = t.Name()

	wantContain := "$GOPATH is not set"
	result, got := GoBin()

	// Require to be error
	if got == nil {
		t.Fatalf("it should return error but got nil: %v", result)
	}

	// Assert to be empty
	if result != "" {
		t.Errorf("it should return empty string on error. got: %v", result)
	}

	// Assert to contain the expected error message
	if !strings.Contains(got.Error(), wantContain) {
		t.Errorf("it should return error with message '%v'. got: %v", wantContain, got)
	}
}

func TestGoBin_golden(t *testing.T) {
	// Set env variable to temporary value and defer restore on Cleanup
	t.Setenv(keyGoBin, t.Name())

	want := t.Name()
	got, err := GoBin()

	// Require to be no error
	if err != nil {
		t.Fatalf("GoBin() should return no error. got: %v", err)
	}

	// Assert to be equal
	if want != got {
		t.Errorf("GoBin() should return %v. got: %v", want, got)
	}
}

func TestInstall_arg_is_command_line_arguments(t *testing.T) {
	err := InstallLatest("command-line-arguments")

	// Require to be error
	if err == nil {
		t.Fatalf("it should return error but got nil")
	}

	// Assert to contain the expected error message
	wantContain := "is devel-binary copied from local environment"
	got := err.Error()
	if !strings.Contains(got, wantContain) {
		t.Errorf("it should return error with message '%v'. got: %v", wantContain, got)
	}
}

func TestInstallLatest_golden(t *testing.T) {
	// Mock the `go` to `echo` command to print instead of executing go.
	//
	// This will succeed executing via `exec.Command` and will not execute the
	// actual `go install <package>` command but `echo install <package>`.
	withGoExecutable(t, "echo")

	err := InstallLatest("github.com/nao1215/gup")

	// Require to be no error
	if err != nil {
		t.Fatalf("it should not return error. got: %v", err)
	}
}

func TestInstall_specificVersion_golden(t *testing.T) {
	// Mock the `go` to `echo` command to print instead of executing go.
	withGoExecutable(t, "echo")

	err := Install("github.com/nao1215/gup", "v1.0.0")
	if err != nil {
		t.Fatalf("it should not return error. got: %v", err)
	}
}

func TestInstallMaster_golden(t *testing.T) {
	// Mock the `go` to `echo` command to print instead of executing go.
	//
	// This will succeed executing via `exec.Command` and will not execute the
	// actual `go install <package>` command but `echo install <package>`.
	withGoExecutable(t, "echo")

	err := InstallMainOrMaster("github.com/nao1215/gup")

	// Require to be no error
	if err != nil {
		t.Fatalf("it should not return error. got: %v", err)
	}
}

func TestIsUpToDate_golden(t *testing.T) {
	for i, test := range []struct {
		curr     string
		latest   string
		currGo   string
		latestGo string
		expect   bool
	}{
		// Regular cases
		{curr: "v1.9.0", latest: "v1.9.1", currGo: "go1.22.4", latestGo: "go1.22.4", expect: false},
		{curr: "v1.9.0", latest: "v1.9.0", currGo: "go1.22.4", latestGo: "go1.22.4", expect: true},
		{curr: "v1.9.1", latest: "v1.9.0", currGo: "go1.22.4", latestGo: "go1.22.4", expect: true},
		{curr: "v1.9.0", latest: "v1.9.0", currGo: "go1.22.1", latestGo: "go1.22.4", expect: false},
		// Irregular cases (untagged versions)
		{
			curr:     "v0.0.0-20220913151710-7c6e287988f3",
			latest:   "v0.0.0-20210608161538-9736a4bde949",
			currGo:   "go1.22.4",
			latestGo: "go1.22.4",
			expect:   true,
		},
		{
			curr:     "v0.0.0-20210608161538-9736a4bde949",
			latest:   "v0.0.0-20220913151710-7c6e287988f3",
			currGo:   "go1.22.4",
			latestGo: "go1.22.4",
			expect:   false,
		},
		// Compatibility between go-style semver and pure-semver
		{curr: "v1.9.0", latest: "1.9.1", currGo: "go1.22.4", latestGo: "go1.22.4", expect: false},
		{curr: "v1.9.1", latest: "1.9.0", currGo: "go1.22.4", latestGo: "go1.22.4", expect: true},
		{curr: "1.9.0", latest: "v1.9.1", currGo: "go1.22.4", latestGo: "go1.22.4", expect: false},
		{curr: "1.9.1", latest: "v1.9.0", currGo: "go1.22.4", latestGo: "go1.22.4", expect: true},
		// Issue #36
		{curr: "v1.9.1-0.20220908165354-f7355b5d2afa", latest: "v1.9.0", currGo: "go1.22.4", latestGo: "go1.22.4", expect: true},
	} {
		verTmp := Version{
			Current: test.curr,
			Latest:  test.latest,
		}
		goVerTmp := Version{
			Current: test.currGo,
			Latest:  test.latestGo,
		}
		pkg := Package{Version: &verTmp, GoVersion: &goVerTmp}

		want := test.expect
		got := pkg.IsPackageUpToDate() && pkg.IsGoUpToDate()

		// Assert to be equal
		if want != got {
			t.Errorf(
				"case #%v failed. got: (\"%v\" >= \"%v\" / \"%v\" >= \"%v\") = %v, want: %v",
				i, test.curr, test.latest, test.currGo, test.latestGo, got, want,
			)
		}
	}
}

func TestVersionUpToDate_golden(t *testing.T) {
	type args struct {
		current   string
		available string
	}
	tests := []struct {
		name string
		args args
		want bool
	}{
		{
			name: "basic test",
			args: args{
				current:   "1.0.0",
				available: "1.0.1",
			},
			want: false,
		},
		{
			name: "unknown treated as newer",
			args: args{
				current:   "1.0.0",
				available: "unknown",
			},
			want: false,
		},
		{
			name: "differing digits, single older",
			args: args{
				current:   "1.2.0",
				available: "1.11.5",
			},
			want: false,
		},
		{
			name: "same version",
			args: args{
				current:   "1.0.0",
				available: "1.0.0",
			},
			want: true,
		},
		{
			name: "current newer",
			args: args{
				current:   "2.0.0",
				available: "1.0.0",
			},
			want: true,
		},
		{
			name: "current patch newer",
			args: args{
				current:   "1.0.1",
				available: "1.0.0",
			},
			want: true,
		},
		{
			name: "current minor newer",
			args: args{
				current:   "1.1.0",
				available: "1.0.1",
			},
			want: true,
		},
		{
			name: "different lengths, current newer",
			args: args{
				current:   "1.0",
				available: "0.9.9",
			},
			want: true,
		},
		{
			name: "additional test, current older major version",
			args: args{
				current:   "0.9.9",
				available: "1.0.0",
			},
			want: false,
		},
		{
			name: "additional test, current older minor version",
			args: args{
				current:   "1.0.0",
				available: "1.1.0",
			},
			want: false,
		},
		{
			name: "additional test, current older patch version",
			args: args{
				current:   "1.0.0",
				available: "1.0.1",
			},
			want: false,
		},
		{
			name: "additional test, current much older version",
			args: args{
				current:   "1.0.0",
				available: "2.0.0",
			},
			want: false,
		},
		{
			name: "additional test, current much newer version",
			args: args{
				current:   "2.0.0",
				available: "1.0.0",
			},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := versionUpToDate(tt.args.current, tt.args.available)
			if got != tt.want {
				t.Errorf("versionUpToDate() test_name=%s, got = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func Test_isModuleBinary(t *testing.T) {
	// The argument is the binary's main module path (buildinfo Main.Path), not
	// its import path.
	for _, tt := range []struct {
		name           string
		mainModulePath string
		want           bool
	}{
		{name: "stdlib/toolchain has no main module", mainModulePath: "", want: false},
		{name: "github.com third-party", mainModulePath: "github.com/nao1215/gup", want: true},
		{name: "golang.org third-party", mainModulePath: "golang.org/x/tools", want: true},
		// Dotless hosts are still third-party modules and must not be dropped
		// as if they were the standard library (issue #299).
		{name: "dotless localhost host", mainModulePath: "localhost/tool", want: true},
		{name: "dotless internal registry host", mainModulePath: "registry/team/tool", want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := isModuleBinary(tt.mainModulePath)
			if got != tt.want {
				t.Errorf("isModuleBinary(%q) = %v, want %v", tt.mainModulePath, got, tt.want)
			}
		})
	}
}

func Test_isStandardLibraryCommand(t *testing.T) {
	for _, tt := range []struct {
		name       string
		importPath string
		want       bool
	}{
		{name: "cmd/go", importPath: "cmd/go", want: true},
		{name: "cmd/gofmt", importPath: "cmd/gofmt", want: true},
		{name: "bare cmd", importPath: "cmd", want: true},
		{name: "third-party github", importPath: "github.com/nao1215/gup", want: false},
		{name: "third-party with cmd subdir", importPath: "github.com/Songmu/ghch/cmd/ghch", want: false},
		{name: "dotless host with cmd subdir", importPath: "localhost/cmd/tool", want: false},
		{name: "empty", importPath: "", want: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := isStandardLibraryCommand(tt.importPath); got != tt.want {
				t.Errorf("isStandardLibraryCommand(%q) = %v, want %v", tt.importPath, got, tt.want)
			}
		})
	}
}

func Test_shouldManageBinary(t *testing.T) {
	for _, tt := range []struct {
		name           string
		importPath     string
		mainModulePath string
		want           bool
	}{
		{name: "third-party module", importPath: "github.com/nao1215/gup", mainModulePath: "github.com/nao1215/gup", want: true},
		{name: "stdlib command without main module", importPath: "cmd/gofmt", mainModulePath: "", want: false},
		// Even if a standard library command ever records a main module, it must
		// still be skipped: "go install cmd/gofmt@latest" is always rejected
		// (issue #206).
		{name: "stdlib command with main module", importPath: "cmd/gofmt", mainModulePath: "cmd/gofmt", want: false},
		// GOPATH-mode/local build: no main module, so it cannot be managed
		// (issue #299).
		{name: "no main module", importPath: "github.com/x/y", mainModulePath: "", want: false},
		// Dotless third-party hosts are still managed when a main module exists.
		{name: "dotless host module", importPath: "localhost/tool", mainModulePath: "localhost/tool", want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldManageBinary(tt.importPath, tt.mainModulePath); got != tt.want {
				t.Errorf("shouldManageBinary(%q, %q) = %v, want %v", tt.importPath, tt.mainModulePath, got, tt.want)
			}
		})
	}
}

func TestGetPackageInformation_std_cmd_filtered(t *testing.T) {
	// Find gofmt binary, which is a standard library command (Path: "cmd/gofmt",
	// no main module). GetPackageInformation should filter it out because it
	// records no main module.
	ctx := context.Background()
	goroot, err := exec.CommandContext(ctx, "go", "env", "GOROOT").Output()
	if err != nil {
		t.Skipf("could not determine GOROOT: %v", err)
	}
	gofmt := filepath.Join(strings.TrimSpace(string(goroot)), "bin", "gofmt")
	if runtime.GOOS == "windows" {
		gofmt += ".exe"
	}
	if _, err := os.Stat(gofmt); err != nil {
		t.Skipf("gofmt not found at %s: %v", gofmt, err)
	}

	result, _ := GetPackageInformation(print.New(io.Discard, io.Discard), []string{gofmt})
	if len(result) != 0 {
		t.Errorf("GetPackageInformation() should filter standard library commands, got: %v", result)
	}
}

func TestNormalizeUpdateChannel(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want UpdateChannel
	}{
		{name: "latest", in: "latest", want: UpdateChannelLatest},
		{name: "main", in: "main", want: UpdateChannelMain},
		{name: "master", in: "master", want: UpdateChannelMaster},
		{name: "pinned", in: "pinned", want: UpdateChannelPinned},
		{name: "upper case", in: "MAIN", want: UpdateChannelMain},
		{name: "blank defaults latest", in: "", want: UpdateChannelLatest},
		{name: "unknown defaults latest", in: "snapshot", want: UpdateChannelLatest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizeUpdateChannel(tt.in)
			if got != tt.want {
				t.Errorf("NormalizeUpdateChannel(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// ============================================================================
//  Methods
// ============================================================================

// ----------------------------------------------------------------------------
//	Type: GoPaths
// ----------------------------------------------------------------------------

func TestGoPaths_EndDryRunMode_fail_if_key_not_set(t *testing.T) {
	// Backup and defer restore
	oldKeyGoBin := keyGoBin
	oldKeyGoPath := keyGoPath
	defer func() {
		keyGoBin = oldKeyGoBin
		keyGoPath = oldKeyGoPath
	}()

	// Mock the key name of the environment variable as empty
	keyGoBin = ""
	keyGoPath = ""

	for i, tt := range []struct {
		name         string
		expectErrMsg string
		reasonErr    string
		tmpGOBIN     string
		tmpGOPATH    string
	}{
		{
			name:         "case GOBIN and GOPATH are empty",
			expectErrMsg: "$GOPATH and $GOBIN is not set",
			reasonErr:    "it should be error if both field GOBIN and GOPATH is empty and env key is not set",
			tmpGOBIN:     "", tmpGOPATH: "",
		},
		{
			name:         "case GOBIN is not empty",
			expectErrMsg: "failed to set GOBIN to env variable",
			reasonErr:    "it should be error if field GOBIN is not empty but env key is not set",
			tmpGOBIN:     "dummy", tmpGOPATH: "",
		},
		{
			name:         "case GOPATH is not empty",
			expectErrMsg: "failed to set GOPATH to env variable",
			reasonErr:    "it should be error if field GOPATH is not empty but env key is not set",
			tmpGOBIN:     "", tmpGOPATH: "dummy",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gp := GoPaths{
				GOBIN:  tt.tmpGOBIN,
				GOPATH: tt.tmpGOPATH,
			}

			err := gp.EndDryRunMode()

			// Require to be error
			if err == nil {
				t.Fatalf("case #%v: EndDryRunMode() should return error. got: nil", i+1)
			}

			// Assert to contain the expected error message
			wantContain := tt.expectErrMsg
			got := err.Error()

			if !strings.Contains(got, wantContain) {
				t.Errorf("case #%v: %v. got: %v, want: %v",
					i+1, tt.reasonErr, got, wantContain,
				)
			}
		})
	}
}

func TestGoPaths_EndDryRunMode_fail_to_remove_temp_dir(t *testing.T) {
	// Backup environment variables. t.Setenv restores on cleanup.
	oldGOBIN := os.Getenv("GOBIN")
	oldGOPATH := os.Getenv("GOPATH")
	t.Setenv("GOBIN", oldGOBIN)
	t.Setenv("GOPATH", oldGOPATH)

	gp := GoPaths{
		GOBIN:   "dummy",
		GOPATH:  "",
		TmpPath: ".", // os.RemoveAll(".") will fail
	}

	// Note: This test should cover the removeTmpDir() method as well
	err := gp.EndDryRunMode()

	// Require to be error
	if err == nil {
		t.Fatal("removeTmpDir() should return error removing '.' directory. got: nil")
	}

	// Assert to contain expected error msg
	wantContain := "temporary directory for dry run remains"
	got := err.Error()

	if !strings.Contains(got, wantContain) {
		t.Errorf("removeTmpDir() should return error with message '%v'. got: %v", wantContain, got)
	}
}

// TestGoPaths_EndDryRunMode_removesTmpDir_even_if_restore_fails covers the issue
// #297 fix: when restoring the env variable fails, the temporary directory must
// still be removed instead of being leaked.
func TestGoPaths_EndDryRunMode_removesTmpDir_even_if_restore_fails(t *testing.T) {
	oldKeyGoBin := keyGoBin
	defer func() { keyGoBin = oldKeyGoBin }()
	// An empty key name makes os.Setenv fail, so the env restore errors out.
	keyGoBin = ""

	// A real temporary directory that EndDryRunMode is expected to remove.
	tmpDir := filepath.Join(t.TempDir(), "dryrun")
	if err := os.MkdirAll(tmpDir, 0o750); err != nil {
		t.Fatalf("failed to set up temp dir: %v", err)
	}

	gp := GoPaths{GOBIN: "dummy", TmpPath: tmpDir}

	err := gp.EndDryRunMode()
	if err == nil {
		t.Fatal("EndDryRunMode() should return error when env restore fails. got: nil")
	}
	if !strings.Contains(err.Error(), "failed to set GOBIN to env variable") {
		t.Errorf("error should report the restore failure. got: %v", err)
	}

	// The temp directory must be gone even though the restore failed.
	if _, statErr := os.Stat(tmpDir); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("temp dir should be removed even when env restore fails. stat err: %v", statErr)
	}
}

// TestGoPaths_EndDryRunMode_removes_read_only_module_cache covers issue #488.
// With $GOBIN unset, dry run points $GOPATH at the temporary directory, so
// `go install` extracts the module cache into it and marks every module
// directory and file read-only. The temporary directory must still be removed.
func TestGoPaths_EndDryRunMode_removes_read_only_module_cache(t *testing.T) {
	t.Setenv("GOPATH", t.Name())

	tmpDir := filepath.Join(t.TempDir(), "dryrun")
	helper_chmodWritableOnCleanup(t, tmpDir)

	// The shape the go command leaves behind: writable parents, a read-only
	// module directory, read-only files inside it.
	moduleDir := filepath.Join(tmpDir, "pkg", "mod", "example.com", "tool@v1.0.0")
	if err := os.MkdirAll(filepath.Join(moduleDir, "internal"), 0o750); err != nil {
		t.Fatalf("failed to set up module dir: %v", err)
	}
	for _, name := range []string{"main.go", filepath.Join("internal", "x.go")} {
		path := filepath.Join(moduleDir, name)
		if err := os.WriteFile(path, []byte("package main\n"), 0o600); err != nil {
			t.Fatalf("failed to write %s: %v", name, err)
		}
		if err := os.Chmod(path, 0o444); err != nil { //nolint:gosec // the read-only module cache layout under test
			t.Fatalf("failed to make %s read-only: %v", name, err)
		}
	}
	for _, dir := range []string{filepath.Join(moduleDir, "internal"), moduleDir} {
		if err := os.Chmod(dir, 0o555); err != nil { //nolint:gosec // the read-only module cache layout under test
			t.Fatalf("failed to make %s read-only: %v", dir, err)
		}
	}

	gp := GoPaths{GOPATH: t.Name(), TmpPath: tmpDir}
	if err := gp.EndDryRunMode(); err != nil {
		t.Fatalf("EndDryRunMode() should remove a read-only module cache. got: %v", err)
	}
	if _, err := os.Stat(tmpDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("temporary directory should be removed after EndDryRunMode(). stat err: %v", err)
	}
}

// TestGoPaths_removeTmpDir_does_not_follow_symlinks verifies that clearing the
// read-only bits stays inside the temporary directory: a symlink pointing
// outside of it must not change the permissions of its target.
func TestGoPaths_removeTmpDir_does_not_follow_symlinks(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "outside.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatalf("failed to write outside file: %v", err)
	}
	if err := os.Chmod(outside, 0o400); err != nil {
		t.Fatalf("failed to make outside file read-only: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(outside, 0o600); err != nil {
			t.Error(err)
		}
	})

	tmpDir := filepath.Join(root, "dryrun")
	if err := os.MkdirAll(tmpDir, 0o750); err != nil {
		t.Fatalf("failed to set up temp dir: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(tmpDir, "link")); err != nil {
		t.Skipf("symlinks are not available here: %v", err)
	}

	gp := GoPaths{TmpPath: tmpDir}
	if err := gp.removeTmpDir(); err != nil {
		t.Fatalf("removeTmpDir() should return no error. got: %v", err)
	}
	if _, err := os.Stat(tmpDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("temporary directory should be removed. stat err: %v", err)
	}
	info, err := os.Stat(outside)
	if err != nil {
		t.Fatalf("the symlink target outside the temp dir must survive. err: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o400 {
		t.Errorf("the symlink target's mode must not change. got: %v, want: %v", info.Mode().Perm(), fs.FileMode(0o400))
	}
}

// helper_chmodWritableOnCleanup makes the tree under root writable again before
// t.TempDir's own cleanup runs, so a failing assertion does not also turn into
// a cleanup error. Cleanups run last-in first-out.
func helper_chmodWritableOnCleanup(t *testing.T, root string) {
	t.Helper()
	t.Cleanup(func() {
		walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type()&fs.ModeSymlink == 0 {
				if err := os.Chmod(path, 0o700); err != nil { //nolint:gosec // restore traversal permissions on the test tree
					t.Error(err)
				}
			}
			return nil
		})
		if walkErr != nil && !errors.Is(walkErr, os.ErrNotExist) {
			t.Error(walkErr)
		}
	})
}

// TestGoPaths_EndDryRunMode_joins_restore_and_remove_errors verifies that when
// both the env restore and the temp-dir removal fail, the returned error
// reports both problems.
func TestGoPaths_EndDryRunMode_joins_restore_and_remove_errors(t *testing.T) {
	oldKeyGoBin := keyGoBin
	defer func() { keyGoBin = oldKeyGoBin }()
	keyGoBin = "" // env restore fails

	gp := GoPaths{GOBIN: "dummy", TmpPath: "."} // os.RemoveAll(".") fails

	err := gp.EndDryRunMode()
	if err == nil {
		t.Fatal("EndDryRunMode() should return error when both restore and removal fail. got: nil")
	}
	got := err.Error()
	if !strings.Contains(got, "failed to set GOBIN to env variable") {
		t.Errorf("joined error should report the restore failure. got: %v", got)
	}
	if !strings.Contains(got, "temporary directory for dry run remains") {
		t.Errorf("joined error should report the removal failure. got: %v", got)
	}
}

// TestGoPaths_StartDryRunMode_removesTmpDir_when_setenv_fails verifies that a
// failed env mutation during StartDryRunMode does not leak the temp directory.
func TestGoPaths_StartDryRunMode_removesTmpDir_when_setenv_fails(t *testing.T) {
	oldKeyGoBin := keyGoBin
	defer func() { keyGoBin = oldKeyGoBin }()
	keyGoBin = "" // makes os.Setenv fail after the temp dir is created

	gp := GoPaths{GOBIN: "dummy"}

	err := gp.StartDryRunMode()
	if err == nil {
		t.Fatal("StartDryRunMode() should return error when env mutation fails. got: nil")
	}
	if gp.TmpPath == "" {
		t.Fatal("StartDryRunMode() should have created a temp dir before failing")
	}
	if _, statErr := os.Stat(gp.TmpPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("temp dir should be removed when StartDryRunMode fails. stat err: %v", statErr)
	}
}

func TestGoPaths_StartDryRunMode_fail_to_get_temp_dir(t *testing.T) {
	// Backup and defer restore
	OldOsMkdirTemp := osMkdirTemp
	defer func() {
		osMkdirTemp = OldOsMkdirTemp
	}()

	expectErrMsg := "forced dummy error"

	// Mock the function to force return error
	osMkdirTemp = func(dir, pattern string) (name string, err error) {
		return "", errors.New(expectErrMsg)
	}

	gp := GoPaths{}

	err := gp.StartDryRunMode()

	// Require to be error
	if err == nil {
		t.Fatalf("if should return error but got nil")
	}

	// Assert to contain expected error msg
	if !strings.Contains(err.Error(), expectErrMsg) {
		t.Errorf(
			"it did not contain the expected error msg. got: %v, want contain: %v",
			err.Error(), expectErrMsg,
		)
	}
}

func TestGoPaths_StartDryRunMode_setsTmpPath(t *testing.T) {
	t.Setenv("GOBIN", t.Name())
	t.Setenv("GOPATH", "")

	gp := NewGoPaths()
	if gp.GOBIN == "" {
		t.Fatal("test setup failed: GOBIN should not be empty")
	}

	if err := gp.StartDryRunMode(); err != nil {
		t.Fatalf("StartDryRunMode() should return no error. got: %v", err)
	}

	if gp.TmpPath == "" {
		t.Fatal("StartDryRunMode() should set TmpPath")
	}

	if got := os.Getenv("GOBIN"); got != gp.TmpPath {
		t.Fatalf("StartDryRunMode() should set GOBIN to TmpPath. got: %s, want: %s", got, gp.TmpPath)
	}

	if _, err := os.Stat(gp.TmpPath); err != nil {
		t.Fatalf("temporary directory should exist while dry-run is active. err: %v", err)
	}

	if err := gp.EndDryRunMode(); err != nil {
		t.Fatalf("EndDryRunMode() should return no error. got: %v", err)
	}

	if got := os.Getenv("GOBIN"); got != t.Name() {
		t.Fatalf("EndDryRunMode() should restore GOBIN. got: %s, want: %s", got, t.Name())
	}

	if _, err := os.Stat(gp.TmpPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary directory should be removed after EndDryRunMode(). err: %v", err)
	}
}

func TestGoPaths_StartDryRunMode_fail_if_key_not_set(t *testing.T) {
	// Backup and defer restore
	oldKeyGoBin := keyGoBin
	oldKeyGoPath := keyGoPath
	defer func() {
		keyGoBin = oldKeyGoBin
		keyGoPath = oldKeyGoPath
	}()

	// Mock the key name of the environment variable as empty
	keyGoBin = ""
	keyGoPath = ""

	for i, tt := range []struct {
		name         string
		expectErrMsg string
		reasonErr    string
		tmpGOBIN     string
		tmpGOPATH    string
	}{
		{
			name:         "case GOBIN and GOPATH are empty",
			expectErrMsg: "$GOPATH and $GOBIN is not set",
			reasonErr:    "it should be error if both field GOBIN and GOPATH is empty and env key is not set",
			tmpGOBIN:     "", tmpGOPATH: "",
		},
		{
			name:         "case GOBIN is not empty",
			expectErrMsg: "failed to set GOBIN to env variable",
			reasonErr:    "it should be error if field GOBIN is not empty but env key is not set",
			tmpGOBIN:     "dummy", tmpGOPATH: "",
		},
		{
			name:         "case GOPATH is not empty",
			expectErrMsg: "failed to set GOPATH to env variable",
			reasonErr:    "it should be error if field GOPATH is not empty but env key is not set",
			tmpGOBIN:     "", tmpGOPATH: "dummy",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gp := GoPaths{
				GOBIN:  tt.tmpGOBIN,
				GOPATH: tt.tmpGOPATH,
			}

			err := gp.StartDryRunMode()

			// Require to be error
			if err == nil {
				t.Fatalf("case #%v: StartDryRunMode() should return error. got: nil", i+1)
			}

			// Assert to contain the expected error message
			expectContain := tt.expectErrMsg
			got := err.Error()

			if !strings.Contains(got, expectContain) {
				t.Errorf("case #%v: %v. got: %v, want: %v",
					i+1, tt.reasonErr, got, expectContain,
				)
			}
		})
	}
}

// ----------------------------------------------------------------------------
//  Type: Package
// ----------------------------------------------------------------------------

func TestNormalizeGoVersionForCompare(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain version", in: "go1.26.0", want: "1.26.0"},
		{name: "rc1", in: "go1.26rc1", want: "1.26rc1"},
		{name: "experiment suffix", in: "go1.26.0-X:nodwarf5", want: "1.26.0"},
		{name: "different experiment", in: "go1.26.0-X:jsonv2", want: "1.26.0"},
		{name: "custom suffix", in: "go1.26.0-bigcorp", want: "1.26.0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeGoVersionForCompare(tt.in); got != tt.want {
				t.Fatalf("normalizeGoVersionForCompare(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestPackage_IsGoUpToDate_customBuildTag(t *testing.T) {
	pkgInfo := Package{
		Name:       "foo",
		ImportPath: "github.com/dummy_name/dummy",
		Version: &Version{
			Current: "v1.9.1",
			Latest:  "v1.9.1",
		},
		GoVersion: &Version{
			Current: "go1.26.0-X:nodwarf5",
			Latest:  "go1.26.0-X:nodwarf5",
		},
	}

	pkgInfo2 := pkgInfo
	pkgInfo2.GoVersion = &Version{
		Current: "go1.26.0-X:jsonv2",
		Latest:  "go1.26.0-X:nodwarf5",
	}

	tests := []struct {
		name string
		in   Package
		want bool
	}{
		{name: "original case", in: pkgInfo, want: true},
		{name: "different custom build tags", in: pkgInfo2, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.in.IsGoUpToDate()
			if got != tt.want {
				t.Fatalf(
					"IsGoUpToDate(%q, %q) = %v, want %v",
					tt.in.GoVersion.Current,
					tt.in.GoVersion.Latest,
					got,
					tt.want,
				)
			}
		})
	}
}

func TestInstallMainOrMaster_mainFailsGenericError_noMasterFallback(t *testing.T) {
	// Point the go command at a path that does not exist so the @main install
	// fails on every OS (no "unknown revision main" on stderr), i.e. a generic
	// (non-branch-not-found) failure. Per #340 gup must surface the @main error
	// and must NOT fall back to @master.
	withGoExecutable(t, filepath.Join(t.TempDir(), "no-such-go-binary"))

	err := InstallMainOrMaster("github.com/example/tool")
	if err == nil {
		t.Fatal("expected error when @main fails")
	}
	if !strings.Contains(err.Error(), "can't install github.com/example/tool") {
		t.Errorf("error should surface the @main install failure, got: %v", err)
	}
	if strings.Contains(err.Error(), "cannot update with @master or @main") {
		t.Errorf("a generic @main failure must not trigger the @master fallback, got: %v", err)
	}
}

func TestVersionUpToDate_invalidVersion(t *testing.T) {
	// invalid versions should return false
	if versionUpToDate("not-a-version", "1.0.0") {
		t.Error("invalid current version should return false")
	}
	if versionUpToDate("1.0.0", "not-a-version") {
		t.Error("invalid available version should return false")
	}
}

func TestGetPackageInformation_emptyList(t *testing.T) {
	result, _ := GetPackageInformation(print.New(io.Discard, io.Discard), []string{})
	if result != nil {
		t.Errorf("expected nil for empty list, got %v", result)
	}
}

const timeoutTestImportPath = "github.com/nao1215/posixer"

// expiredContext returns a context whose deadline is already in the past.
func expiredContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Hour))
	t.Cleanup(cancel)
	return ctx
}

// canceledContext returns a context that has already been canceled.
func canceledContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestInstallWithContext_Timeout(t *testing.T) {
	err := InstallWithContext(expiredContext(t), timeoutTestImportPath, "latest")
	if err == nil {
		t.Fatal("InstallWithContext should fail when the context deadline is exceeded")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Errorf("error should report a timeout, got: %v", err)
	}
	// The timeout error must name the runnable command and the --timeout hint
	// so users can rerun or relax the limit (issue #318).
	if !strings.Contains(err.Error(), "go install "+timeoutTestImportPath+"@latest") {
		t.Errorf("error should include the runnable go install command, got: %v", err)
	}
	if !strings.Contains(err.Error(), "--timeout") {
		t.Errorf("error should hint at the --timeout flag, got: %v", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error should wrap context.DeadlineExceeded, got: %v", err)
	}
}

func TestInstallWithContext_Cancel(t *testing.T) {
	err := InstallWithContext(canceledContext(t), timeoutTestImportPath, "latest")
	if err == nil {
		t.Fatal("InstallWithContext should fail when the context is canceled")
	}
	if !strings.Contains(err.Error(), "canceled") {
		t.Errorf("error should report a cancellation, got: %v", err)
	}
}

func TestGetLatestVerWithContext_Timeout(t *testing.T) {
	_, err := GetLatestVerWithContext(expiredContext(t), timeoutTestImportPath)
	if err == nil {
		t.Fatal("GetLatestVerWithContext should fail when the context deadline is exceeded")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Errorf("error should report a timeout, got: %v", err)
	}
	// The version-check timeout uses "go list" (not "go install") and hints at
	// the --timeout flag (issue #318).
	if !strings.Contains(err.Error(), "go list -m "+timeoutTestImportPath+"@latest") {
		t.Errorf("error should include the runnable go list command, got: %v", err)
	}
	if !strings.Contains(err.Error(), "--timeout") {
		t.Errorf("error should hint at the --timeout flag, got: %v", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error should wrap context.DeadlineExceeded, got: %v", err)
	}
}

func TestGetLatestVerWithContext_Cancel(t *testing.T) {
	_, err := GetLatestVerWithContext(canceledContext(t), timeoutTestImportPath)
	if err == nil {
		t.Fatal("GetLatestVerWithContext should fail when the context is canceled")
	}
	if !strings.Contains(err.Error(), "canceled") {
		t.Errorf("error should report a cancellation, got: %v", err)
	}
}

// errorCauseAfterPrefix returns the part of the error message after the
// "<prefix>:\n" header, trimmed. It is empty when the error carries no cause.
func errorCauseAfterPrefix(t *testing.T, err error, prefix string) string {
	t.Helper()
	return strings.TrimSpace(strings.TrimPrefix(err.Error(), prefix+":"))
}

// TestInstallWithContext_EmptyStderrFallback covers issue #298: when the go
// subprocess fails without writing to stderr (as a killed process does), the
// error must still name a cause (from err.Error()) instead of being empty.
func TestInstallWithContext_EmptyStderrFallback(t *testing.T) {
	// A missing command fails on every OS while leaving stderr empty, and with
	// context.Background() ctx.Err() is nil so the fallback branch is reached.
	withGoExecutable(t, "gup-nonexistent-go-command-for-test")

	err := InstallWithContext(context.Background(), timeoutTestImportPath, "latest")
	if err == nil {
		t.Fatal("InstallWithContext should fail when the go command is missing")
	}
	if !strings.Contains(err.Error(), "can't install") {
		t.Errorf("error should report the install failure, got: %v", err)
	}
	prefix := "can't install " + timeoutTestImportPath
	if errorCauseAfterPrefix(t, err, prefix) == "" {
		t.Errorf("error should include a non-empty cause when stderr is empty, got: %v", err)
	}
}

// TestGetVerWithContext_EmptyStderrFallback is the GetVerWithContext counterpart
// of TestInstallWithContext_EmptyStderrFallback (issue #298).
func TestGetVerWithContext_EmptyStderrFallback(t *testing.T) {
	withGoExecutable(t, "gup-nonexistent-go-command-for-test")

	_, err := GetVerWithContext(context.Background(), timeoutTestImportPath, "latest")
	if err == nil {
		t.Fatal("GetVerWithContext should fail when the go command is missing")
	}
	if !strings.Contains(err.Error(), "can't check") {
		t.Errorf("error should report the version-check failure, got: %v", err)
	}
	prefix := "can't check " + timeoutTestImportPath
	if errorCauseAfterPrefix(t, err, prefix) == "" {
		t.Errorf("error should include a non-empty cause when stderr is empty, got: %v", err)
	}
}

func TestRemoveTmpDirReportsInvalidRoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	gp := &GoPaths{TmpPath: path}
	if err := gp.removeTmpDir(); err == nil {
		t.Fatal("expected error opening a non-directory root")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cleanup did not remove file: %v", err)
	}
}

func Test_installEnv(t *testing.T) {
	ctx := context.Background()
	if got := installEnv(ctx, nil, ""); got != nil {
		t.Errorf("installEnv() with nothing to add = %v, want nil", got)
	}
	base := []string{"A=1"}
	got := installEnv(WithInstallDir(ctx, "/scratch"), base, "go1.30.0+auto")
	want := []string{"A=1", envGoToolchain + "=go1.30.0+auto", keyGoBin + "=/scratch"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("installEnv() = %v, want %v", got, want)
	}
}

func TestUnmanagedReason(t *testing.T) {
	t.Run("toolchain command", func(t *testing.T) {
		gofmt, err := exec.LookPath("gofmt")
		if err != nil {
			t.Skip("gofmt is not on PATH")
		}
		if got := UnmanagedReason(gofmt); got != "is a command of the Go toolchain (cmd/gofmt)" {
			t.Errorf("UnmanagedReason(gofmt) = %q", got)
		}
	})
	t.Run("unreadable file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "junk")
		if err := os.WriteFile(path, []byte("not a binary"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := UnmanagedReason(path); got != "" {
			t.Errorf("UnmanagedReason(junk) = %q, want empty", got)
		}
	})
}

func TestBuildSpec_Equal(t *testing.T) {
	a := BuildSpec{Tags: []string{"netgo", "osusergo"}, Trimpath: true, Ldflags: []string{"-s", "-w"}}
	if !a.Equal(BuildSpec{Tags: []string{"osusergo", "netgo"}, Trimpath: true, Ldflags: []string{"-s", "-w"}}) {
		t.Error("tag order should not matter")
	}
	for _, b := range []BuildSpec{
		{Tags: []string{"netgo"}, Trimpath: true, Ldflags: []string{"-s", "-w"}},
		{Tags: []string{"netgo", "osusergo"}, Ldflags: []string{"-s", "-w"}},
		{Tags: []string{"netgo", "osusergo"}, Trimpath: true},
		{Tags: []string{"netgo", "osusergo"}, Trimpath: true, Ldflags: []string{"-s", "-w"}, Gcflags: []string{"-N"}},
	} {
		if a.Equal(b) {
			t.Errorf("%+v should differ from %+v", b, a)
		}
	}
	if !(BuildSpec{}).Equal(BuildSpec{Tags: []string{}}) {
		t.Error("nil and empty tags should be equal")
	}
}

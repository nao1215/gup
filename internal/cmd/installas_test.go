//nolint:paralleltest // tests set GOBIN
package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/nao1215/gup/internal/lockfile"
)

func Test_binaryNameFromImportPathWith_majorVersionSuffix(t *testing.T) {
	tests := []struct {
		importPath string
		want       string
	}{
		{importPath: "example.com/tool/v2", want: testBinTool},
		{importPath: "example.com/tool/cmd/tool/v10", want: testBinTool},
		{importPath: "example.com/tool/v1", want: "v1"},
		{importPath: "example.com/tool/v0", want: "v0"},
		{importPath: "example.com/tool/v2x", want: "v2x"},
		{importPath: "v2", want: "v2"},
	}
	for _, tt := range tests {
		if got := binaryNameFromImportPathWith(tt.importPath, testGOOSLinux, ""); got != tt.want {
			t.Errorf("binaryNameFromImportPathWith(%q) = %q, want %q", tt.importPath, got, tt.want)
		}
	}
}

func Test_localBinaryNameFor(t *testing.T) {
	tests := []struct {
		name, goos, want string
	}{
		{name: testBinTool, goos: testGOOSLinux, want: testBinTool},
		{name: testBinToolExe, goos: testGOOSLinux, want: testBinTool},
		{name: "tool.EXE", goos: testGOOSLinux, want: testBinTool},
		{name: testBinTool, goos: goosWindows, want: testBinToolExe},
		{name: testBinToolExe, goos: goosWindows, want: testBinToolExe},
		{name: " ", goos: testGOOSLinux, want: ""},
	}
	for _, tt := range tests {
		if got := localBinaryNameFor(tt.name, tt.goos); got != tt.want {
			t.Errorf("localBinaryNameFor(%q, %q) = %q, want %q", tt.name, tt.goos, got, tt.want)
		}
	}
}

const testBinToolExe = "tool.exe"

func exeName(name string) string {
	if runtime.GOOS == goosWindows {
		return name + exeSuffix
	}
	return name
}

// fakeGoInstall writes a file named after the import path into $GOBIN, the
// way `go install` does, reading GOBIN from the environment the install would
// get (the scratch directory when installAs redirects it).
func fakeGoInstall(t *testing.T, gobin *string) func(context.Context) error {
	t.Helper()
	return func(context.Context) error {
		return os.WriteFile(filepath.Join(*gobin, exeName(testBinTool)), []byte("new"), 0o600)
	}
}

func Test_installAs_plainInstallWhenNotRenamed(t *testing.T) {
	gobin := t.TempDir()
	t.Setenv("GOBIN", gobin)

	called := false
	err := installAs(context.Background(), exeName(testBinTool), "example.com/tool", func(ctx context.Context) error {
		called = true
		return nil
	})
	if err != nil || !called {
		t.Fatalf("installAs() = %v, called = %v", err, called)
	}
	entries, err := os.ReadDir(gobin)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("a scratch directory was left in GOBIN: %v", entries)
	}
}

func Test_installAs_replacesRenamedBinary(t *testing.T) {
	gobin := t.TempDir()
	t.Setenv("GOBIN", gobin)
	renamed := filepath.Join(gobin, exeName("mytool"))
	if err := os.WriteFile(renamed, []byte(testNameOld), 0o600); err != nil {
		t.Fatal(err)
	}

	err := installAs(context.Background(), exeName("mytool"), "example.com/tool", func(ctx context.Context) error {
		// The real install reads GOBIN from the context; write into the
		// only directory installAs created.
		entries, err := os.ReadDir(gobin)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() {
				scratch := filepath.Join(gobin, e.Name())
				return fakeGoInstall(t, &scratch)(ctx)
			}
		}
		return errors.New("no scratch directory")
	})
	if err != nil {
		t.Fatalf("installAs() = %v", err)
	}
	got, err := os.ReadFile(renamed) //nolint:gosec // a path inside t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Errorf("renamed binary = %q, want the new build", got)
	}
	entries, err := os.ReadDir(gobin)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("GOBIN holds %d entries, want only the renamed binary", len(entries))
	}
}

func Test_installAs_failedInstallKeepsRenamedBinary(t *testing.T) {
	gobin := t.TempDir()
	t.Setenv("GOBIN", gobin)
	renamed := filepath.Join(gobin, exeName("mytool"))
	if err := os.WriteFile(renamed, []byte(testNameOld), 0o600); err != nil {
		t.Fatal(err)
	}
	wantErr := errors.New("build failed")

	err := installAs(context.Background(), exeName("mytool"), "example.com/tool", func(context.Context) error { return wantErr })
	if !errors.Is(err, wantErr) {
		t.Fatalf("installAs() = %v, want %v", err, wantErr)
	}
	got, err := os.ReadFile(renamed) //nolint:gosec // a path inside t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != testNameOld {
		t.Errorf("renamed binary = %q, want it untouched", got)
	}
	entries, err := os.ReadDir(gobin)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("GOBIN holds %d entries after a failed install", len(entries))
	}
}

func Test_installAs_noBinaryProduced(t *testing.T) {
	t.Setenv("GOBIN", t.TempDir())
	err := installAs(context.Background(), exeName("mytool"), "example.com/tool", func(context.Context) error { return nil })
	if err == nil {
		t.Fatal("installAs() succeeded although go install wrote nothing")
	}
}

func Test_installAs_rejectsUnsafeName(t *testing.T) {
	t.Setenv("GOBIN", t.TempDir())
	err := installAs(context.Background(), "../mytool", "example.com/tool", func(context.Context) error {
		t.Fatal("install ran for an unsafe name")
		return nil
	})
	if err == nil {
		t.Fatal("installAs() accepted an unsafe name")
	}
}

func Test_installAs_rejectsLockFileName(t *testing.T) {
	t.Setenv("GOBIN", t.TempDir())
	err := installAs(context.Background(), lockfile.DirLockName, "example.com/tool", func(context.Context) error {
		t.Fatal("install ran for the lock file name")
		return nil
	})
	if err == nil {
		t.Fatal("installAs() accepted the lock file name")
	}
}

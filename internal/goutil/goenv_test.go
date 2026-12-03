//nolint:paralleltest // these tests set environment variables and swap goCommandContext
package goutil

import (
	"context"
	"encoding/json"
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// goEnvJSON is what `go env -json GOBIN GOPATH` prints for gobin and gopath.
func goEnvJSON(t *testing.T, gobin, gopath string) string {
	t.Helper()
	out, err := json.Marshal(map[string]string{keyGoBin: gobin, keyGoPath: gopath})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// countGoCalls swaps goCommandContext for a helper printing stdout and returns
// a pointer to the number of go invocations.
func countGoCalls(t *testing.T, stdout string) *int {
	t.Helper()
	old := goCommandContext
	t.Cleanup(func() { goCommandContext = old })
	calls := 0
	goCommandContext = func(ctx context.Context, args ...string) *exec.Cmd {
		calls++
		cmd := helperCommand(ctx, args...)
		cmd.Env = append(os.Environ(), envHelperProcess+"=1", envHelperStdout+"="+stdout)
		return cmd
	}
	return &calls
}

func TestFirstGoPath(t *testing.T) {
	sep := string(os.PathListSeparator)
	a := filepath.Join(t.TempDir(), "a")
	b := filepath.Join(t.TempDir(), "b")
	tests := []struct {
		name, gopath, want string
	}{
		{"single entry", a, a},
		{"list uses the first entry", a + sep + b, a},
		{"leading empty entry is skipped", sep + a + sep + b, a},
		{"trailing separator", a + sep, a},
		{"empty", "", ""},
		{"only separators", sep + sep, ""},
	}
	if os.PathListSeparator == ';' {
		tests = append(tests, struct{ name, gopath, want string }{
			"windows separator", `C:\Users\me\go;D:\shared\go`, `C:\Users\me\go`,
		})
	} else {
		tests = append(tests, struct{ name, gopath, want string }{
			"semicolon is not a separator outside windows", "/a;/b", "/a;/b",
		})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := firstGoPath(tt.gopath); got != tt.want {
				t.Errorf("firstGoPath(%q) = %q, want %q", tt.gopath, got, tt.want)
			}
		})
	}
}

func TestGoBin_gopathList(t *testing.T) {
	sep := string(os.PathListSeparator)
	first := filepath.Join(t.TempDir(), "first")
	second := filepath.Join(t.TempDir(), "second")

	for _, gopath := range []string{first + sep + second, sep + first + sep + second} {
		t.Run(gopath, func(t *testing.T) {
			t.Setenv(keyGoBin, "")
			t.Setenv(keyGoPath, gopath)
			countGoCalls(t, goEnvJSON(t, "", gopath))

			got, err := GoBin()
			if err != nil {
				t.Fatalf("GoBin() unexpected error: %v", err)
			}
			if want := filepath.Join(first, "bin"); got != want {
				t.Errorf("GoBin() = %q, want %q", got, want)
			}
		})
	}
}

func TestGoBin_gopathListFromGoEnv(t *testing.T) {
	sep := string(os.PathListSeparator)
	first := filepath.Join(t.TempDir(), "first")
	t.Setenv(keyGoBin, "")
	t.Setenv(keyGoPath, "")
	countGoCalls(t, goEnvJSON(t, "", first+sep+filepath.Join(t.TempDir(), "second")))

	got, err := GoBin()
	if err != nil {
		t.Fatalf("GoBin() unexpected error: %v", err)
	}
	if want := filepath.Join(first, "bin"); got != want {
		t.Errorf("GoBin() = %q, want %q", got, want)
	}
}

// A GOBIN written with `go env -w` is only visible through `go env`, and it wins
// over GOPATH even when GOPATH is in the environment, as it does for go install.
func TestGoBin_goEnvWrittenGOBIN(t *testing.T) {
	written := filepath.Join(t.TempDir(), "written")
	for _, envGOPATH := range []string{"", filepath.Join(t.TempDir(), "gopath")} {
		t.Run("GOPATH="+envGOPATH, func(t *testing.T) {
			t.Setenv(keyGoBin, "")
			t.Setenv(keyGoPath, envGOPATH)
			calls := countGoCalls(t, goEnvJSON(t, written, filepath.Join(t.TempDir(), "default")))

			got, err := GoBin()
			if err != nil {
				t.Fatalf("GoBin() unexpected error: %v", err)
			}
			if got != written {
				t.Errorf("GoBin() = %q, want the go env -w GOBIN %q", got, written)
			}
			if *calls != 1 {
				t.Errorf("GoBin() ran go %d times, want 1", *calls)
			}
		})
	}
}

func TestGoBin_environmentWinsOverGoEnv(t *testing.T) {
	t.Run("GOBIN", func(t *testing.T) {
		envGOBIN := filepath.Join(t.TempDir(), "env")
		t.Setenv(keyGoBin, envGOBIN)
		calls := countGoCalls(t, goEnvJSON(t, filepath.Join(t.TempDir(), "file"), ""))

		got, err := GoBin()
		if err != nil {
			t.Fatalf("GoBin() unexpected error: %v", err)
		}
		if got != envGOBIN {
			t.Errorf("GoBin() = %q, want the environment's %q", got, envGOBIN)
		}
		if *calls != 0 {
			t.Errorf("GoBin() ran go %d times with GOBIN in the environment, want 0", *calls)
		}
	})
	t.Run("GOPATH", func(t *testing.T) {
		envGOPATH := filepath.Join(t.TempDir(), "env")
		t.Setenv(keyGoBin, "")
		t.Setenv(keyGoPath, envGOPATH)
		countGoCalls(t, goEnvJSON(t, "", filepath.Join(t.TempDir(), "file")))

		got, err := GoBin()
		if err != nil {
			t.Fatalf("GoBin() unexpected error: %v", err)
		}
		if want := filepath.Join(envGOPATH, "bin"); got != want {
			t.Errorf("GoBin() = %q, want %q", got, want)
		}
	})
}

func TestGoBin_goEnvFails(t *testing.T) {
	t.Setenv(keyGoBin, "")
	t.Setenv(keyGoPath, "")
	withHelperProcess(t, helperProcessConfig{stderr: goEnvFailure, exit: 1})

	got, err := GoBin()
	first := firstGoPath(build.Default.GOPATH)
	if first == "" {
		if err == nil {
			t.Errorf("GoBin() = %q, want an error without any GOPATH", got)
		}
		return
	}
	if err != nil {
		t.Fatalf("GoBin() unexpected error: %v", err)
	}
	if want := filepath.Join(first, "bin"); got != want {
		t.Errorf("GoBin() = %q, want go/build's default %q", got, want)
	}
}

// Dry run must override a GOBIN written with `go env -w`: pointing GOPATH at
// the temporary directory would leave go install writing into the real GOBIN.
func TestNewGoPaths_goEnvWrittenGOBIN(t *testing.T) {
	written := filepath.Join(t.TempDir(), "written")
	t.Setenv(keyGoBin, "")
	t.Setenv(keyGoPath, "")
	countGoCalls(t, goEnvJSON(t, written, filepath.Join(t.TempDir(), "gopath")))

	gp := NewGoPaths()
	if gp.GOBIN != written {
		t.Fatalf("NewGoPaths().GOBIN = %q, want %q", gp.GOBIN, written)
	}
	if err := gp.StartDryRunMode(); err != nil {
		t.Fatalf("StartDryRunMode() unexpected error: %v", err)
	}
	if got := os.Getenv(keyGoBin); got != gp.TmpPath {
		t.Errorf("GOBIN during dry run = %q, want the temporary directory %q", got, gp.TmpPath)
	}
	if err := gp.EndDryRunMode(); err != nil {
		t.Fatalf("EndDryRunMode() unexpected error: %v", err)
	}
	if got := os.Getenv(keyGoBin); got != "" {
		t.Errorf("GOBIN after dry run = %q, want the empty value it had before", got)
	}
}

func TestReadGoEnv(t *testing.T) {
	t.Run("passes keys, environment and directory", func(t *testing.T) {
		dir := t.TempDir()
		var gotArgs []string
		var gotCmd *exec.Cmd
		old := goCommandContext
		t.Cleanup(func() { goCommandContext = old })
		goCommandContext = func(ctx context.Context, args ...string) *exec.Cmd {
			gotArgs = args
			gotCmd = helperCommand(ctx, args...)
			return gotCmd
		}
		env := append(os.Environ(), envHelperProcess+"=1", envHelperStdout+`={"GOOS":"linux"}`)

		got, err := readGoEnv(context.Background(), env, dir, "GOOS")
		if err != nil {
			t.Fatalf("readGoEnv() unexpected error: %v", err)
		}
		if got["GOOS"] != "linux" {
			t.Errorf("readGoEnv() = %v, want GOOS=linux", got)
		}
		if strings.Join(gotArgs, " ") != "env -json GOOS" {
			t.Errorf("go was run with %q, want env -json GOOS", gotArgs)
		}
		if gotCmd.Dir != dir {
			t.Errorf("go ran in %q, want %q", gotCmd.Dir, dir)
		}
	})
	t.Run("failure carries stderr", func(t *testing.T) {
		withHelperProcess(t, helperProcessConfig{stderr: goEnvFailure, exit: 1})
		if _, err := readGoEnv(context.Background(), nil, "", "GOOS"); err == nil || !strings.Contains(err.Error(), goEnvFailure) {
			t.Errorf("readGoEnv() error = %v, want it to carry %q", err, goEnvFailure)
		}
	})
	t.Run("output that is not JSON", func(t *testing.T) {
		withHelperProcess(t, helperProcessConfig{stdout: "linux\n"})
		if _, err := readGoEnv(context.Background(), nil, "", "GOOS"); err == nil {
			t.Error("readGoEnv() want an error for output that is not JSON")
		}
	})
}

package goutil

import (
	"context"
	"debug/buildinfo"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

// Flag literals shared by the tables below.
const (
	argTagsNetgo = "-tags=netgo,osusergo"
	argTrimpath  = "-trimpath"
	argStrip     = "-ldflags=-s -w"
	argDebug     = "-gcflags=-N -l"
	nameLdflags  = "ldflags"
	nameTags     = "tags"
)

func settings(kv ...string) []debug.BuildSetting {
	s := []debug.BuildSetting{{Key: "GOOS", Value: "linux"}, {Key: "GOARCH", Value: "amd64"}}
	for i := 0; i+1 < len(kv); i += 2 {
		s = append(s, debug.BuildSetting{Key: kv[i], Value: kv[i+1]})
	}
	return s
}

func inheritedArgList(b *InheritedBuild) []string {
	if b == nil {
		return nil
	}
	args := make([]string, 0, len(b.spec.flags()))
	for _, f := range b.spec.flags() {
		args = append(args, f.arg)
	}
	return args
}

func TestNewInheritedBuild(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		settings []debug.BuildSetting
		want     []string
	}{
		{"plain build has nothing to inherit", settings("-buildmode", "exe", "-compiler", "gc", "CGO_ENABLED", "1", "GOAMD64", "v1"), nil},
		{"machine settings are never inherited", settings("-buildmode", "pie", "CGO_ENABLED", "0", "GOAMD64", "v4", "-race", "true"), nil},
		{nameTags, settings("-tags", "netgo,osusergo"), []string{argTagsNetgo}},
		{"tags with a dot and underscore", settings("-tags", "go1.22,with_x"), []string{"-tags=go1.22,with_x"}},
		{"tags with an unexpected character are dropped", settings("-tags", "a;b"), nil},
		{"empty tag entry is dropped", settings("-tags", "a,,b"), nil},
		{"trimpath", settings(argTrimpath, "true"), []string{argTrimpath}},
		{"trimpath false", settings(argTrimpath, "false"), nil},
		{"strip flags", settings("-ldflags", "-s -w"), []string{argStrip}},
		{"strip flags are normalized", settings("-ldflags", "  -w\t-s "), []string{"-ldflags=-w -s"}},
		{"-X is never inherited", settings("-ldflags", "-s -w -X main.version=v1.0.0"), nil},
		{"-buildid is never inherited", settings("-ldflags", "-buildid=abc"), nil},
		{"external linker is never inherited", settings("-ldflags", "-linkmode=external -extld=/bin/sh"), nil},
		{"debug gcflags", settings("-gcflags", "-N -l"), []string{argDebug}},
		{"pattern gcflags are dropped", settings("-gcflags", "all=-N -l"), nil},
		{"asmflags are dropped", settings("-asmflags", argTrimpath), nil},
		{"flags come out in the order Go records them", settings("-gcflags", "-N -l", "-ldflags", "-s", "-tags", "x", argTrimpath, "true"),
			[]string{argDebug, "-ldflags=-s", "-tags=x", argTrimpath}},
		{"no target recorded", []debug.BuildSetting{{Key: "-tags", Value: "x"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := inheritedArgList(newInheritedBuild("example.com/tool", tt.settings))
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("inherited flags mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestGoflagsNames(t *testing.T) {
	t.Parallel()

	tests := []struct {
		goflags string
		want    []string
		ok      bool
	}{
		{"", nil, true},
		{"-tags=lab", []string{nameTags}, true},
		{"-tags=", []string{nameTags}, true},
		{"  -trimpath=false\t-mod=mod ", []string{"trimpath", "mod"}, true},
		{"--tags=x", []string{nameTags}, true},
		{`"-ldflags=-s -w" -tags=x`, []string{nameLdflags, nameTags}, true},
		{`'-ldflags=-s -w'`, []string{nameLdflags}, true},
		{`-ldflags=-s -w`, []string{nameLdflags, "w"}, true},
		{`"-ldflags=-s`, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.goflags, func(t *testing.T) {
			t.Parallel()
			got, ok := goflagsNames(tt.goflags)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			for _, n := range tt.want {
				if !got[n] {
					t.Errorf("name %q missing from %v", n, got)
				}
			}
			if len(got) != len(tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestInheritedBuildOnlyForSameImportPath(t *testing.T) {
	t.Parallel()

	p := Package{Inherited: newInheritedBuild("example.com/old", settings("-tags", "x"))}
	ctx := WithInheritedBuild(context.Background(), p)
	if a := inheritedBuild(ctx, "example.com/old"); a == nil || a.build != p.Inherited {
		t.Fatal("flags for the binary's own import path were not found")
	}
	if inheritedBuild(ctx, "example.com/renamed") != nil {
		t.Fatal("flags leaked to a different import path (a renamed module)")
	}
	if got := WithInheritedBuild(context.Background(), Package{}); got.Value(inheritedBuildKey{}) != nil {
		t.Fatal("a binary without flags must leave the context unchanged")
	}
}

// TestNewInheritedBuild_realBuilds builds a program with real flags and checks
// what gup reads back from the build info the go command wrote.
func TestNewInheritedBuild_realBuilds(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds binaries")
	}
	goCmd, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go command is not on PATH")
	}
	mod := t.TempDir()
	writeFile(t, filepath.Join(mod, "go.mod"), "module example.com/flagtool\n\ngo 1.22\n")
	writeFile(t, filepath.Join(mod, "main.go"), "package main\n\nvar v = \"x\"\n\nfunc main() { println(v) }\n")

	tests := []struct {
		name  string
		flags []string
		env   []string
		want  []string
	}{
		{"plain", nil, nil, nil},
		{"machine settings only", nil, []string{"CGO_ENABLED=0", "GOAMD64=v3"}, nil},
		{"tags and trimpath", []string{argTagsNetgo, argTrimpath}, nil, []string{argTagsNetgo, argTrimpath}},
		{"tags from GOFLAGS are recorded the same way", nil, []string{"GOFLAGS=-tags=bindata"}, []string{"-tags=bindata"}},
		{"strip", []string{argStrip}, nil, []string{argStrip}},
		// With -trimpath Go does not record -ldflags at all, so only
		// -trimpath can come back.
		{"strip hidden by trimpath", []string{argTrimpath, argStrip}, nil, []string{argTrimpath}},
		{"version stamp", []string{"-ldflags=-X main.v=1"}, nil, nil},
		{"debug build", []string{argDebug}, nil, []string{argDebug}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			bin := filepath.Join(t.TempDir(), "flagtool")
			args := append(append([]string{"build"}, tt.flags...), "-o", bin, ".")
			build := exec.CommandContext(context.Background(), goCmd, args...) //nolint:gosec // test-controlled arguments
			build.Dir = mod
			build.Env = append(append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOARCH=amd64"), tt.env...)
			if msg, err := build.CombinedOutput(); err != nil {
				t.Fatalf("go build: %v\n%s", err, msg)
			}
			info, err := buildinfo.ReadFile(bin)
			if err != nil {
				t.Fatal(err)
			}
			got := inheritedArgList(newInheritedBuild(info.Path, info.Settings))
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("inherited flags mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func inheritCtx(t *testing.T, kv ...string) context.Context {
	t.Helper()
	p := Package{Inherited: newInheritedBuild(timeoutTestImportPath, settings(kv...))}
	return WithInheritedBuild(context.Background(), p)
}

//nolint:paralleltest // swaps the goCommandContext seam
func TestInstallWithContext_inheritedFlagsFallBack(t *testing.T) {
	withHelperInherit(t, "fail")
	ctx := inheritCtx(t, "-tags", "legacy")
	if err := InstallWithContext(ctx, timeoutTestImportPath, "latest"); err != nil {
		t.Fatalf("the ordinary install should run after the flagged one fails: %v", err)
	}
	if diff := cmp.Diff([]string{"-tags=legacy"}, DroppedInheritedFlags(ctx)); diff != "" {
		t.Errorf("dropped flags mismatch (-want +got):\n%s", diff)
	}
}

//nolint:paralleltest // swaps the goCommandContext seam
func TestInstallWithContext_inheritedFlagsTimeoutNamesFlaggedCommand(t *testing.T) {
	withHelperInherit(t, "hang")
	ctx, cancel := context.WithTimeout(inheritCtx(t, "-tags", "lab", "-ldflags", "-s -w"), 2*time.Second)
	defer cancel()
	err := InstallWithContext(ctx, timeoutTestImportPath, "latest")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want a timeout, got %v", err)
	}
	want := "go install \"-ldflags=-s -w\" -tags=lab " + timeoutTestImportPath + "@latest"
	if !strings.Contains(err.Error(), want) {
		t.Errorf("the error should name the command that ran out of time, %q; got: %v", want, err)
	}
}

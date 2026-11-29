package goutil

import (
	"debug/buildinfo"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const (
	testLinux    = "linux"
	testAMD64Key = "GOAMD64"
)

func TestInstallBuildSettings(t *testing.T) {
	t.Setenv(cgoEnabledKey, "")
	t.Setenv("GOARM64", "")
	withHelperProcess(t, helperProcessConfig{stdout: `{"GOHOSTOS":"linux","GOHOSTARCH":"arm64","GOARM64":"v8.0","CGO_ENABLED":"1","GOENV":"off"}`})
	settings := []debug.BuildSetting{
		{Key: "-tags", Value: "netgo,osusergo"},
		{Key: "-trimpath", Value: "true"},
		{Key: gcflagsKey, Value: "all=-N -l"},
		{Key: ldflagsKey, Value: "-s -w"},
		{Key: "GOARCH", Value: "arm64"},
		{Key: "GOARM64", Value: "v8.2"},
		{Key: "GOOS", Value: testLinux},
		{Key: cgoEnabledKey, Value: "0"},
		{Key: envGoFlags, Value: "-a"},
		{Key: "GOTOOLCHAIN", Value: goVer1264},
		{Key: "GOBIN", Value: "/old/bin"},
		{Key: gcflagsKey, Value: "all=-N -importcfg old.cfg"},
		{Key: ldflagsKey, Value: "-w -extld /old/linker"},
		{Key: ldflagsKey, Value: "-X main.version=v1"},
	}
	supported, skipped := recordedBuildSettings("", settings)
	if diff := cmp.Diff([]string{gcflagsKey, ldflagsKey, ldflagsKey}, skipped); diff != "" {
		t.Errorf("skipped settings (-want +got):\n%s", diff)
	}
	binDir := t.TempDir()
	args, env, err := installBuildSettings(WithBuildSettings(t.Context(), supported, binDir))
	if err != nil {
		t.Fatal(err)
	}
	wantArgs := []string{"install", "-gcflags=all=-N -l", "-ldflags=-s -w", "-tags=netgo,osusergo"}
	if diff := cmp.Diff(wantArgs, args); diff != "" {
		t.Errorf("install arguments (-want +got):\n%s", diff)
	}
	wantEnv := []string{"GOBIN=" + binDir, "CGO_ENABLED=0", "GOARM64=v8.2"}
	if diff := cmp.Diff(wantEnv, env); diff != "" {
		t.Errorf("install environment overrides (-want +got):\n%s", diff)
	}
}

func TestRecordedDefaultsUsePlainInstall(t *testing.T) { //nolint:paralleltest // swaps the go command for a helper process
	const goenv = `{"GOHOSTOS":"linux","GOHOSTARCH":"amd64","CGO_ENABLED":"1","GOAMD64":"v1","GOENV":"off"}`
	withHelperProcess(t, helperProcessConfig{stdout: goenv})
	recorded, _ := recordedBuildSettings("", []debug.BuildSetting{
		{Key: "GOOS", Value: testLinux}, {Key: "GOARCH", Value: "amd64"},
		{Key: testAMD64Key, Value: "v1"}, {Key: cgoEnabledKey, Value: "1"}, {Key: buildmodeKey, Value: modeExe},
	})
	bin := t.TempDir()
	args, env, err := installBuildSettings(WithBuildSettings(t.Context(), recorded, bin))
	if err != nil || !slices.Equal(args, []string{"install"}) || !slices.Equal(env, []string{"GOBIN=" + bin}) {
		t.Fatalf("install arguments %q, environment %q, error %v", args, env, err)
	}
}

func TestBuildSettingsRespectCaller(t *testing.T) {
	path := filepath.Join(t.TempDir(), "go.env")
	writeFile(t, path, "GOAMD64=v1\n")
	t.Setenv(cgoEnabledKey, "1")
	s := BuildSettings{testAMD64Key: "v4", cgoEnabledKey: "0", "-tags": "netgo", gcflagsKey: "-l", ldflagsKey: "-s"}
	effective := map[string]string{"GOENV": path, testAMD64Key: "v1", cgoEnabledKey: "1", envGoFlags: `--tags= '-ldflags=-X main.v=custom'`}
	got, err := s.forGoEnv(effective)
	if err != nil || !maps.Equal(got, BuildSettings{gcflagsKey: "-l"}) {
		t.Fatalf("per-tool settings after caller overrides = %v, error %v", got, err)
	}
}

func TestInstrumentationUsesGoDefaults(t *testing.T) {
	t.Setenv(cgoEnabledKey, "")
	recorded := BuildSettings{buildmodeKey: modePIE, cgoEnabledKey: "0", gcflagsKey: "-l"}
	for _, tt := range []struct {
		flags   string
		enabled bool
	}{
		{"-race", true},
		{"--race=1", true},
		{"-asan=true -race=false", true},
		{"-msan", true},
		{"-race --race=false", false},
		{"", false},
	} {
		env := map[string]string{envGoFlags: tt.flags, cgoEnabledKey: "1", "GOENV": "off"}
		got, err := recorded.forGoEnv(env)
		want := recorded
		if tt.enabled {
			want = BuildSettings{gcflagsKey: "-l"}
		}
		if err != nil || !maps.Equal(got, want) {
			t.Errorf("GOFLAGS=%q: got %v, %v; want %v", tt.flags, got, err, want)
		}
	}
}

func TestQuotedToolFlags(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		key, value string
		want       bool
	}{
		{gcflagsKey, " all = '-N' \"-l\" ", true},
		{ldflagsKey, "-s '-w'", true},
		{gcflagsKey, "all='-N''-l'", true},
		{gcflagsKey, "'-N' '-l'", false}, // Go requires a selector before a leading quote.
		{gcflagsKey, "all='-N -l'", false},
		{ldflagsKey, "all='-s' '-w", false},
		{ldflagsKey, "all='-s' -extld /tmp/linker", false},
		{gcflagsKey, "example.org/tool=-l", false},
	} {
		if got := SupportedBuildSetting(tt.key, tt.value); got != tt.want {
			t.Errorf("SupportedBuildSetting(%q, %q) = %v, want %v", tt.key, tt.value, got, tt.want)
		}
	}
}

func TestTrimpathLinkerFlags(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	source := filepath.Join(dir, "main.go")
	writeFile(t, source, "package main\nfunc main() {}\n")
	for _, flags := range []string{"", "-w", "-s -w"} {
		bin := filepath.Join(dir, "tool")
		cmd := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-ldflags="+flags, "-o", bin, source) //nolint:gosec // fixed test fixture and flags
		cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build with %q: %v\n%s", flags, err, out)
		}
		info, err := buildinfo.ReadFile(bin)
		if err != nil {
			t.Fatal(err)
		}
		got, skipped := recordedBuildSettings(bin, info.Settings)
		if got[ldflagsKey] != flags || !strings.Contains(strings.Join(skipped, ", "), "Go omits the original flags") {
			t.Errorf("build with %q: recovered %q, warnings %v", flags, got[ldflagsKey], skipped)
		}
	}
}

//nolint:paralleltest // tests share package seams with the rest of the cmd tests
package cmd

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/nao1215/gup/internal/goutil"
)

func Test_isLocalBuild(t *testing.T) {
	tests := []struct {
		name string
		pkg  goutil.Package
		want bool
	}{
		{name: "(devel)", pkg: goutil.Package{Version: &goutil.Version{Current: develVersionParen}}, want: true},
		{name: "devel", pkg: goutil.Package{Version: &goutil.Version{Current: develVersion}}, want: true},
		{name: "padded", pkg: goutil.Package{Version: &goutil.Version{Current: " (devel) "}}, want: true},
		{name: "release", pkg: goutil.Package{Version: &goutil.Version{Current: testVersion123}}, want: false},
		{name: "pseudo-version", pkg: goutil.Package{Version: &goutil.Version{Current: "v0.0.0-20250101000000-abcdefabcdef"}}, want: false},
		{name: "nil version", pkg: goutil.Package{}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isLocalBuild(tt.pkg); got != tt.want {
				t.Errorf("isLocalBuild() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_skipLocalBuild_doesNotTouchTheCallersVersion(t *testing.T) {
	orig := &goutil.Version{Current: develVersionParen}
	res := skipLocalBuild(goutil.Package{Name: "tool", Version: orig}, skipLocalBuildCheck)

	if res.status != statusSkipped || !res.skipped || res.err != nil {
		t.Fatalf("skipLocalBuild() = %+v, want a skipped result without error", res)
	}
	if res.pkg.Version.Latest != develVersionParen {
		t.Errorf("latest = %q, want (devel)", res.pkg.Version.Latest)
	}
	if orig.Latest != "" {
		t.Errorf("the caller's Version was modified: latest = %q", orig.Latest)
	}
}

func localBuildFixture() []goutil.Package {
	return []goutil.Package{
		{
			Name:       "localtool",
			ImportPath: "example.com/localtool",
			ModulePath: "example.com/localtool",
			Version:    &goutil.Version{Current: develVersionParen},
			GoVersion:  &goutil.Version{Current: testGoVersion1224, Latest: testGoVersion1224},
		},
	}
}

func Test_doCheck_skipsLocalBuildWithoutLookingItUp(t *testing.T) {
	deps := testDeps()
	deps.getLatestVer = func(context.Context, string) (string, error) {
		return "", errors.New("a local build must not be looked up")
	}
	p, buf := newTestPrinter()

	if got := doCheck(deps, p, localBuildFixture(), 1, 0, false, false); got != 0 {
		t.Fatalf("doCheck() = %d, want 0\n%s", got, buf.String())
	}
	if !strings.Contains(buf.String(), "skip localtool: "+skipLocalBuildCheck) {
		t.Errorf("missing skip line:\n%s", buf.String())
	}
}

func Test_updateWithChannels_skipsLocalBuild(t *testing.T) {
	deps := testDeps()
	deps.getLatestVer = func(context.Context, string) (string, error) {
		return "", errors.New("a local build must not be looked up")
	}
	deps.installLatest = func(context.Context, string) error {
		return errors.New("a local build must not be installed")
	}
	p, buf := newTestPrinter()

	code, succeeded, _ := updateWithChannels(deps, p, localBuildFixture(), false, false, 1, false, nil, nil, 0, false, true)
	if code != 0 {
		t.Fatalf("updateWithChannels() = %d, want 0\n%s", code, buf.String())
	}
	if len(succeeded) != 0 {
		t.Errorf("a skipped local build was recorded as updated: %+v", succeeded)
	}
	if !strings.Contains(buf.String(), "gup: 0 updated, 0 up-to-date, 0 failed, 1 skipped") {
		t.Errorf("missing quiet summary:\n%s", buf.String())
	}
	if strings.Contains(buf.String(), "skip localtool") {
		t.Errorf("--quiet printed the skip line:\n%s", buf.String())
	}
}

func Test_summarizeResults_omitsSkippedWhenZero(t *testing.T) {
	got := summarizeResults([]updateResult{{status: statusUpToDate}}, true)
	if got != "gup: 0 update available, 1 up-to-date, 0 failed" {
		t.Errorf("summarizeResults() = %q", got)
	}
}

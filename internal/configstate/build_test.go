package configstate

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/nao1215/gup/internal/goutil"
)

const buildTestTag = "lab"

// pin, unpin and update's channel save rewrite gup.json; each must keep a
// saved "build" entry (#579). Only export writes build flags.

func buildPkg(t *testing.T, channel goutil.UpdateChannel, tags ...string) goutil.Package {
	t.Helper()
	var inherited *goutil.InheritedBuild
	if len(tags) > 0 {
		var err error
		inherited, err = goutil.NewInheritedBuildFromConfig("example.com/tool", goutil.BuildSpec{Tags: tags})
		if err != nil {
			t.Fatal(err)
		}
	}
	return goutil.Package{Name: testToolName, ImportPath: "example.com/tool", Version: &goutil.Version{Current: testVer100}, UpdateChannel: channel, Inherited: inherited}
}

func tagsOf(pkgs []goutil.Package) []string {
	if len(pkgs) != 1 {
		return nil
	}
	return pkgs[0].Inherited.Spec().Tags
}

func TestSetPinKeepsBuild(t *testing.T) {
	t.Parallel()
	got, err := SetPin([]goutil.Package{buildPkg(t, goutil.UpdateChannelLatest, buildTestTag)}, buildPkg(t, goutil.UpdateChannelLatest), testVer100)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{buildTestTag}, tagsOf(got)); diff != "" {
		t.Errorf("pin dropped the build entry (-want +got):\n%s", diff)
	}
}

func TestSetPinDoesNotAddBuild(t *testing.T) {
	t.Parallel()
	got, err := SetPin(nil, buildPkg(t, goutil.UpdateChannelLatest, "fromBinary"), testVer100)
	if err != nil {
		t.Fatal(err)
	}
	if tags := tagsOf(got); tags != nil {
		t.Errorf("pin must not write build flags, got %v", tags)
	}
}

func TestRemovePinKeepsBuild(t *testing.T) {
	t.Parallel()
	pinned := buildPkg(t, goutil.UpdateChannelPinned, buildTestTag)
	pinned.PinnedVersion = testVer100
	got, changed := RemovePin([]goutil.Package{pinned}, pinned)
	if !changed {
		t.Fatal("unpin did not change the entry")
	}
	if diff := cmp.Diff([]string{buildTestTag}, tagsOf(got)); diff != "" {
		t.Errorf("unpin dropped the build entry (-want +got):\n%s", diff)
	}
}

func TestMergePackagesKeepsSavedBuildAndAddsNone(t *testing.T) {
	t.Parallel()
	saved := []goutil.Package{buildPkg(t, goutil.UpdateChannelLatest, buildTestTag)}
	updated := []goutil.Package{buildPkg(t, goutil.UpdateChannelLatest, "fromBinary")}
	got := MergePackages(saved, updated, map[string]goutil.UpdateChannel{testToolName: goutil.UpdateChannelMain}, nil)
	if diff := cmp.Diff([]string{buildTestTag}, tagsOf(got)); diff != "" {
		t.Errorf("update's channel save must keep the saved build entry (-want +got):\n%s", diff)
	}
	got = MergePackages(nil, updated, map[string]goutil.UpdateChannel{testToolName: goutil.UpdateChannelMain}, nil)
	if tags := tagsOf(got); tags != nil {
		t.Errorf("update's channel save must not add build flags, got %v", tags)
	}
}

func TestMergePackagesKeepsBuildAcrossRename(t *testing.T) {
	t.Parallel()
	saved := []goutil.Package{buildPkg(t, goutil.UpdateChannelLatest, buildTestTag)}
	renamed := goutil.Package{Name: "newtool", ImportPath: "example.net/newtool", Version: &goutil.Version{Current: testVer100}, UpdateChannel: goutil.UpdateChannelLatest}
	got := MergePackages(saved, []goutil.Package{renamed}, nil, map[string]string{testToolName: "newtool"})
	if diff := cmp.Diff([]string{buildTestTag}, tagsOf(got)); diff != "" {
		t.Errorf("a rename that changes name and import path must keep the saved build entry (-want +got):\n%s", diff)
	}
}

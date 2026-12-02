package cmd

import (
	"path/filepath"
	"testing"

	"github.com/nao1215/gup/internal/goutil"
)

const testGalVersion = "v1.1.1"

func Test_alreadyInstalled(t *testing.T) {
	t.Parallel()
	// Copy the fixture under the name this OS gives it (gal.exe on Windows),
	// which is where alreadyInstalled looks for the entry "gal".
	dir := t.TempDir()
	helper_CopyFile(t, filepath.Join("testdata", "check_success", testBinGal), filepath.Join(dir, localBinaryName(testBinGal)))
	const galPath = "github.com/nao1215/gal/cmd/gal"
	got, ok := goutil.InstalledBuild(filepath.Join(dir, localBinaryName(testBinGal)))
	if !ok {
		t.Fatal("testdata gal is not readable")
	}
	recorded, err := goutil.NewInheritedBuildFromConfig(galPath, got.Spec)
	if err != nil {
		t.Fatal(err)
	}
	gal := goutil.Package{Name: testBinGal, ImportPath: galPath, Inherited: recorded}

	native := got.Target
	tests := []struct {
		name   string
		dir    string
		target goutil.BuildTarget
		pkg    goutil.Package
		ver    string
		want   bool
	}{
		{name: "same path, version and flags", dir: dir, target: native, pkg: gal, ver: testGalVersion, want: true},
		{name: "other version", dir: dir, target: native, pkg: gal, ver: rvV110, want: false},
		{name: "latest is always installed", dir: dir, target: native, pkg: gal, ver: latestKeyword, want: false},
		{name: "other import path", dir: dir, target: native, pkg: goutil.Package{Name: testBinGal, ImportPath: "example.com/gal", Inherited: recorded}, ver: testGalVersion, want: false},
		{name: "not in dir", dir: dir, target: native, pkg: goutil.Package{Name: "nothere", ImportPath: galPath}, ver: testGalVersion, want: false},
		{name: "unsafe name", dir: dir, target: native, pkg: goutil.Package{Name: "../gal", ImportPath: galPath}, ver: testGalVersion, want: false},
		{name: "no dir", dir: "", target: native, pkg: gal, ver: testGalVersion, want: false},
		{name: "built for another target", dir: dir, target: goutil.BuildTarget{GOOS: "plan9", GOARCH: got.Target.GOARCH, Level: got.Target.Level}, pkg: gal, ver: testGalVersion, want: false},
		{name: "other CPU level", dir: dir, target: goutil.BuildTarget{GOOS: got.Target.GOOS, GOARCH: got.Target.GOARCH, Level: "v99"}, pkg: gal, ver: testGalVersion, want: false},
		{name: "unknown target", dir: dir, target: goutil.BuildTarget{}, pkg: gal, ver: testGalVersion, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := alreadyInstalled(tt.dir, tt.target, tt.pkg, tt.ver); got != tt.want {
				t.Errorf("alreadyInstalled() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_checkDistinctNames(t *testing.T) {
	t.Parallel()
	ok := []goutil.Package{{Name: "a"}, {Name: "b"}}
	if err := checkDistinctNames(ok); err != nil {
		t.Errorf("checkDistinctNames(distinct) = %v", err)
	}
	dup := []goutil.Package{{Name: "a"}, {Name: "b"}, {Name: "a"}}
	if err := checkDistinctNames(dup); err == nil {
		t.Error("checkDistinctNames accepted two entries named a")
	}
	exe := []goutil.Package{{Name: testBinTool}, {Name: testBinToolExe}}
	if err := checkDistinctNames(exe); err == nil {
		t.Error("checkDistinctNames accepted tool and tool.exe, which install to one file")
	}
}

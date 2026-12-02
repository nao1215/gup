package cmd

import (
	"path/filepath"
	"testing"

	"github.com/nao1215/gup/internal/goutil"
)

const testGalVersion = "v1.1.1"

func Test_alreadyInstalled(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("testdata", "check_success")
	const galPath = "github.com/nao1215/gal/cmd/gal"
	_, _, spec, ok := goutil.InstalledBuild(filepath.Join(dir, testBinGal))
	if !ok {
		t.Fatal("testdata gal is not readable")
	}
	recorded, err := goutil.NewInheritedBuildFromConfig(galPath, spec)
	if err != nil {
		t.Fatal(err)
	}
	gal := goutil.Package{Name: testBinGal, ImportPath: galPath, Inherited: recorded}

	tests := []struct {
		name string
		dir  string
		pkg  goutil.Package
		ver  string
		want bool
	}{
		{name: "same path, version and flags", dir: dir, pkg: gal, ver: testGalVersion, want: true},
		{name: "other version", dir: dir, pkg: gal, ver: rvV110, want: false},
		{name: "latest is always installed", dir: dir, pkg: gal, ver: latestKeyword, want: false},
		{name: "other import path", dir: dir, pkg: goutil.Package{Name: testBinGal, ImportPath: "example.com/gal", Inherited: recorded}, ver: testGalVersion, want: false},
		{name: "not in dir", dir: dir, pkg: goutil.Package{Name: "nothere", ImportPath: galPath}, ver: testGalVersion, want: false},
		{name: "unsafe name", dir: dir, pkg: goutil.Package{Name: "../gal", ImportPath: galPath}, ver: testGalVersion, want: false},
		{name: "no dir", dir: "", pkg: gal, ver: testGalVersion, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := alreadyInstalled(tt.dir, tt.pkg, tt.ver); got != tt.want {
				t.Errorf("alreadyInstalled() = %v, want %v", got, tt.want)
			}
		})
	}
}

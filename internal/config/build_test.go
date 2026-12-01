package config

import (
	"bytes"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/nao1215/gup/internal/goutil"
)

// The "build" entry of gup.json (#579).

const buildTestImportB = "example.com/b"

func TestReadConfFile_buildEntry(t *testing.T) {
	t.Parallel()

	path := writeTempConf(t, `{"schema_version":1,"packages":[
  {"name":"a","import_path":"example.com/a","version":"latest","channel":"latest",
   "build":{"tags":["netgo","osusergo"],"trimpath":true,"ldflags":["-s","-w"],"gcflags":["-N","-l"]}},
  {"name":"b","import_path":"example.com/b","version":"latest","channel":"latest"}]}`)
	pkgs, err := ReadConfFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := goutil.BuildSpec{Tags: []string{"netgo", "osusergo"}, Trimpath: true, Ldflags: []string{"-s", "-w"}, Gcflags: []string{"-N", "-l"}}
	if diff := cmp.Diff(want, pkgs[0].Inherited.Spec()); diff != "" {
		t.Errorf("build entry mismatch (-want +got):\n%s", diff)
	}
	if pkgs[1].Inherited != nil {
		t.Errorf("an entry without build must carry no flags, got %+v", pkgs[1].Inherited.Spec())
	}
}

func TestReadConfFile_buildEntryInPinnedV2(t *testing.T) {
	t.Parallel()

	path := writeTempConf(t, `{"schema_version":2,"packages":[
  {"name":"a","import_path":"example.com/a","version":"v1.0.0","channel":"pinned","build":{"tags":["lab"]}}]}`)
	pkgs, err := ReadConfFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if pkgs[0].PinnedVersion != pinTestV100 || len(pkgs[0].Inherited.Spec().Tags) != 1 {
		t.Errorf("pin and build must both load, got pin %q build %+v", pkgs[0].PinnedVersion, pkgs[0].Inherited.Spec())
	}
}

func TestReadConfFile_emptyBuildEntryIsNoFlags(t *testing.T) {
	t.Parallel()

	path := writeTempConf(t, `{"schema_version":1,"packages":[
  {"name":"a","import_path":"example.com/a","version":"latest","channel":"latest","build":{}}]}`)
	pkgs, err := ReadConfFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if pkgs[0].Inherited != nil {
		t.Errorf("an empty build entry must carry no flags, got %+v", pkgs[0].Inherited.Spec())
	}
}

func TestReadConfFile_buildEntryRejectsOtherFlags(t *testing.T) {
	t.Parallel()

	for _, build := range []string{
		`{"tags":["a;b"]}`,
		`{"tags":[""]}`,
		`{"ldflags":["-X","main.v=1"]}`,
		`{"ldflags":["-extld=/bin/sh"]}`,
		`{"gcflags":["all=-N"]}`,
	} {
		t.Run(build, func(t *testing.T) {
			t.Parallel()
			path := writeTempConf(t, `{"schema_version":1,"packages":[
  {"name":"a","import_path":"example.com/a","version":"latest","channel":"latest","build":`+build+`}]}`)
			_, err := ReadConfFile(path)
			if err == nil {
				t.Fatal("a build entry outside what gup carries over must be rejected")
			}
			if !strings.Contains(err.Error(), `package "a"`) || !strings.Contains(err.Error(), `"build"`) {
				t.Errorf("the error must name the package and the build entry, got: %v", err)
			}
		})
	}
}

func TestWriteConfFile_buildEntryRoundTrip(t *testing.T) {
	t.Parallel()

	inherited, err := goutil.NewInheritedBuildFromConfig("example.com/a", goutil.BuildSpec{Tags: []string{"netgo"}, Trimpath: true})
	if err != nil {
		t.Fatal(err)
	}
	pkgs := []goutil.Package{
		{Name: "a", ImportPath: "example.com/a", Version: &goutil.Version{Current: pinTestV100}, UpdateChannel: goutil.UpdateChannelLatest, Inherited: inherited},
		{Name: "b", ImportPath: buildTestImportB, Version: &goutil.Version{Current: pinTestV100}, UpdateChannel: goutil.UpdateChannelLatest},
	}
	var buf bytes.Buffer
	if err := WriteConfFile(&buf, pkgs); err != nil {
		t.Fatal(err)
	}
	want := `{
  "schema_version": 1,
  "packages": [
    {
      "name": "a",
      "import_path": "example.com/a",
      "version": "v1.0.0",
      "channel": "latest",
      "build": {
        "tags": [
          "netgo"
        ],
        "trimpath": true
      }
    },
    {
      "name": "b",
      "import_path": "example.com/b",
      "version": "v1.0.0",
      "channel": "latest"
    }
  ]
}
`
	if diff := cmp.Diff(want, buf.String()); diff != "" {
		t.Fatalf("written gup.json mismatch (-want +got):\n%s", diff)
	}
	got, err := parseConf(buf.Bytes(), "gup.json")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(inherited.Spec(), got[0].Inherited.Spec()); diff != "" {
		t.Errorf("build entry did not survive a round trip (-want +got):\n%s", diff)
	}
}

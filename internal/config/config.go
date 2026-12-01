// Package config define gup command setting.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/adrg/xdg"
	"github.com/nao1215/gup/internal/cmdinfo"
	"github.com/nao1215/gup/internal/fileutil"
	"github.com/nao1215/gup/internal/goutil"
)

// ConfigFileName is gup command configuration file.
const ConfigFileName = "gup.json"

// Config schema versions. v1 is the original format (latest/main/master
// channels only). v2 adds the "pinned" channel, whose entries carry a concrete
// target version. A gup.json is written as v2 only when it actually contains a
// pinned package, so environments with no pins keep producing the v1 format an
// older gup can still read. Writing "channel": "pinned" into a v1 file would be
// unsafe because an older gup normalizes unknown channels to @latest; emitting
// v2 instead makes an older gup fail fast on the unsupported schema_version
// rather than silently unpin the package.
const (
	configSchemaVersionV1 = 1
	configSchemaVersionV2 = 2
)

// Placeholder version strings that are normalized to "latest" when persisted,
// because none of them names a concrete, installable module version.
const (
	versionLatest      = "latest"
	versionDevel       = "devel"
	versionDevelParen  = "(devel)"
	versionUnknownWord = "unknown"
)

type configFile struct {
	SchemaVersion int             `json:"schema_version"`
	Packages      []configPackage `json:"packages"`
}

type configPackage struct {
	Name       string `json:"name"`
	ImportPath string `json:"import_path"`
	Version    string `json:"version"`
	Channel    string `json:"channel"`
	// Build holds the build flags import installs the package with (#579). It
	// is omitted when there are none, so a file without build flags keeps the
	// exact bytes earlier releases write. It stays in schema v1/v2: a release
	// that predates it ignores the field and installs without the flags, which
	// is what every release did before, instead of failing on a new schema.
	Build *configBuild `json:"build,omitempty"`
}

// configBuild is the "build" entry of a package. See goutil.BuildSpec.
type configBuild struct {
	Tags     []string `json:"tags,omitempty"`
	Trimpath bool     `json:"trimpath,omitempty"`
	Ldflags  []string `json:"ldflags,omitempty"`
	Gcflags  []string `json:"gcflags,omitempty"`
}

// FilePath return configuration-file path.
func FilePath() string {
	return filepath.Join(DirPath(), ConfigFileName)
}

// LocalFilePath returns the path to gup.json in the current directory.
func LocalFilePath() string {
	return filepath.Join(".", ConfigFileName)
}

// DirPath return directory path that store configuration-file.
// Default path is $HOME/.config/gup.
func DirPath() string {
	return filepath.Join(xdg.ConfigHome, cmdinfo.Name)
}

// ResolveImportFilePath resolves the gup.json path used by import.
// Priority:
//   - an explicit path always wins.
//   - if exactly one auto-detected candidate (the user-level config or
//     ./gup.json) exists, that candidate is used.
//   - if both candidates exist and no explicit path is given, the choice is
//     ambiguous and an error is returned so the caller can ask the user to
//     rerun with --file.
//   - if neither candidate exists, the user-level config path is returned so
//     the caller can report it as "not found".
func ResolveImportFilePath(explicitPath string) (string, error) {
	explicitPath = strings.TrimSpace(explicitPath)
	if explicitPath != "" {
		// An explicit --file path that points at a directory is a user mistake.
		// Reject it here with a precise error instead of letting import fall
		// through to a misleading "not found" (IsFile reports false for a
		// directory), matching the auto-detected-candidate handling below.
		if fileutil.IsDir(explicitPath) {
			return "", fmt.Errorf("%s is a directory, not a gup.json file", explicitPath)
		}
		return explicitPath, nil
	}

	defaultPath := FilePath()
	local := LocalFilePath()

	// An auto-detected candidate that exists as a directory is a user mistake,
	// not "no config". IsFile reports false for directories, so without this
	// check the directory would be silently ignored and import would fall back
	// to the other candidate or "not found". Reject it so the caller fails fast,
	// matching configstate.ReadFileIfExists's directory handling (#367, #368).
	if fileutil.IsDir(local) {
		return "", fmt.Errorf("%s is a directory, not a gup.json file", local)
	}
	if fileutil.IsDir(defaultPath) {
		return "", fmt.Errorf("%s is a directory, not a gup.json file", defaultPath)
	}

	defaultExists := fileutil.IsFile(defaultPath)
	localExists := fileutil.IsFile(local)

	if defaultExists && localExists {
		return "", fmt.Errorf(
			"multiple gup.json candidates found (%s and %s); rerun with --file to choose one",
			defaultPath, local)
	}
	if localExists {
		return local, nil
	}
	return defaultPath, nil
}

// ResolveExportFilePath resolves config file path for export.
// Priority: explicit path > default config path.
func ResolveExportFilePath(explicitPath string) string {
	explicitPath = strings.TrimSpace(explicitPath)
	if explicitPath != "" {
		return explicitPath
	}
	return FilePath()
}

// ReadConfFile return contents of configuration-file (package information).
func ReadConfFile(path string) ([]goutil.Package, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("can't read %s: %w", path, err)
	}
	return parseConf(raw, path)
}

// parseConf decodes the contents of a gup.json file. path is used only to name
// the file in error messages. It is the pure core of ReadConfFile, kept separate
// so the decoding rules can be tested (and fuzzed) without touching the disk.
func parseConf(raw []byte, path string) ([]goutil.Package, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return []goutil.Package{}, nil
	}

	conf := configFile{}
	if err := json.Unmarshal(raw, &conf); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	if conf.SchemaVersion != configSchemaVersionV1 && conf.SchemaVersion != configSchemaVersionV2 {
		return nil, fmt.Errorf("%s has unsupported schema_version: %d (supported: %d, %d)",
			path, conf.SchemaVersion, configSchemaVersionV1, configSchemaVersionV2)
	}

	pkgs := make([]goutil.Package, 0, len(conf.Packages))
	for i, v := range conf.Packages {
		name := strings.TrimSpace(v.Name)
		importPath := strings.TrimSpace(v.ImportPath)
		version := strings.TrimSpace(v.Version)
		if name == "" || importPath == "" || version == "" {
			return nil, fmt.Errorf("%s contains invalid package entry at index %d", path, i)
		}

		// Channels are parsed strictly: an unknown channel is an error rather than
		// being silently treated as @latest, so a misread config can never update a
		// binary from the wrong source (#pinning safety rule).
		channel, err := goutil.ParseConfigChannel(v.Channel)
		if err != nil {
			return nil, fmt.Errorf("%s package %q: %w", path, name, err)
		}

		pinnedVersion := ""
		if channel == goutil.UpdateChannelPinned {
			// A pinned channel is only meaningful in schema v2. An older gup writes
			// v1 and normalizes unknown channels to @latest, so a v1 file that claims
			// "pinned" is ambiguous/hand-edited: fail fast instead of guessing.
			if conf.SchemaVersion < configSchemaVersionV2 {
				return nil, fmt.Errorf("%s package %q: channel \"pinned\" requires schema_version %d, but file is schema_version %d",
					path, name, configSchemaVersionV2, conf.SchemaVersion)
			}
			// An invalid pin is never degraded to @latest or silently unpinned: the
			// whole read fails, naming the entry and how to repair the file by hand.
			if err := goutil.ValidatePinnedVersion(version); err != nil {
				return nil, fmt.Errorf("%s package %q: %w (to fix it, edit %s and set this entry's \"version\" to such a version, or set its \"channel\" to \"latest\" to unpin it)",
					path, name, err, path)
			}
			pinnedVersion = version
		}

		var inherited *goutil.InheritedBuild
		if v.Build != nil {
			// A value outside what gup carries over fails the whole read, like an
			// invalid pin, so a hand-edited file can't reach the go command.
			inherited, err = goutil.NewInheritedBuildFromConfig(importPath, goutil.BuildSpec{
				Tags: v.Build.Tags, Trimpath: v.Build.Trimpath, Ldflags: v.Build.Ldflags, Gcflags: v.Build.Gcflags,
			})
			if err != nil {
				return nil, fmt.Errorf("%s package %q: invalid \"build\": %w (to fix it, edit %s and correct or remove this entry's \"build\")",
					path, name, err, path)
			}
		}

		binVer := goutil.Version{Current: version, Latest: ""}
		goVer := goutil.Version{Current: "<from gup.json>", Latest: ""}
		pkgs = append(pkgs, goutil.Package{
			Name:          name,
			ImportPath:    importPath,
			Version:       new(binVer),
			GoVersion:     new(goVer),
			UpdateChannel: channel,
			PinnedVersion: pinnedVersion,
			Inherited:     inherited,
		})
	}

	return pkgs, nil
}

// WriteConfFile write package information at configuration-file.
func WriteConfFile(file io.Writer, pkgs []goutil.Package) error {
	conf := configFile{
		SchemaVersion: schemaVersionFor(pkgs),
		Packages:      make([]configPackage, 0, len(pkgs)),
	}

	for _, v := range pkgs {
		channel := goutil.NormalizeUpdateChannel(string(v.UpdateChannel))
		version, err := versionForChannel(v, channel)
		if err != nil {
			return fmt.Errorf("can't write package %q: %w", v.Name, err)
		}
		conf.Packages = append(conf.Packages, configPackage{
			Name:       v.Name,
			ImportPath: v.ImportPath,
			Version:    version,
			Channel:    string(channel),
			Build:      buildFor(v),
		})
	}

	out, err := json.MarshalIndent(conf, "", "  ")
	if err != nil {
		return fmt.Errorf("can't marshal gup.json JSON: %w", err)
	}
	out = append(out, '\n')

	_, err = file.Write(out)
	if err != nil {
		return fmt.Errorf("can't write gup.json: %w", err)
	}
	return nil
}

// buildFor returns the "build" entry to write for p, or nil when p carries no
// build flags.
func buildFor(p goutil.Package) *configBuild {
	s := p.Inherited.Spec()
	if len(s.Tags) == 0 && !s.Trimpath && len(s.Ldflags) == 0 && len(s.Gcflags) == 0 {
		return nil
	}
	return &configBuild{Tags: s.Tags, Trimpath: s.Trimpath, Ldflags: s.Ldflags, Gcflags: s.Gcflags}
}

// normalizeConfVersion is the single place that decides which version string is
// persisted to gup.json. Placeholder versions that are not real, installable
// versions ("", "(devel)"/"devel", and "unknown") are normalized to "latest".
// Persisting "unknown" would make versionUpToDate never match it and force a
// needless reinstall on every run (see issue #300). All gup.json writes go
// through WriteConfFile, which calls this, so the behavior can't diverge by
// path.
func normalizeConfVersion(version string) string {
	version = strings.TrimSpace(version)
	if version == "" || version == versionDevelParen || version == versionDevel || version == versionUnknownWord {
		return versionLatest
	}
	return version
}

// schemaVersionFor picks the schema version to write: v2 when any package is
// pinned (so the "pinned" channel is only ever emitted under a schema that
// understands it), otherwise v1 so environments without pins keep producing a
// file an older gup can read unchanged.
func schemaVersionFor(pkgs []goutil.Package) int {
	for _, v := range pkgs {
		if goutil.NormalizeUpdateChannel(string(v.UpdateChannel)) == goutil.UpdateChannelPinned {
			return configSchemaVersionV2
		}
	}
	return configSchemaVersionV1
}

// versionForChannel returns the version string to persist for a package. For a
// pinned package the concrete pinned target is written (from PinnedVersion,
// falling back to the recorded current version) and validated so an unsafe pin
// is never written to disk - a pin must never degrade into "latest". For every
// other channel the existing placeholder normalization applies.
func versionForChannel(p goutil.Package, channel goutil.UpdateChannel) (string, error) {
	if channel == goutil.UpdateChannelPinned {
		// Persist only the explicit pin target. Falling back to Version.Current
		// (the installed version) could silently write the wrong version - losing a
		// downgrade pin - so an empty PinnedVersion fails fast instead.
		version := strings.TrimSpace(p.PinnedVersion)
		if err := goutil.ValidatePinnedVersion(version); err != nil {
			return "", err
		}
		return version, nil
	}
	if p.Version != nil {
		return normalizeConfVersion(p.Version.Current), nil
	}
	return versionLatest, nil
}

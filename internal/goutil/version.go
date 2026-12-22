package goutil

import (
	"strings"

	"golang.org/x/mod/semver"
)

// Package is package information.
type Package struct {
	// Name is package name
	Name string
	// ImportPath is the package import path used by 'go install'
	ImportPath string
	// ModulePath is path where go.mod is stored.
	// May not be set if module path cannot be determined
	ModulePath string
	// Version store Package version (current and latest).
	Version *Version
	// GoVersion stores version of Go toolchain
	GoVersion *Version
	// UpdateChannel stores preferred update channel.
	UpdateChannel UpdateChannel
	// PinnedVersion is the concrete target version when UpdateChannel is
	// "pinned". It is empty for every other channel. It is kept separate from
	// Version.Current (the installed version) so a pin can downgrade a binary and
	// so check/update compare the installed version against the pin target
	// without consulting @latest.
	PinnedVersion string
	// Inherited holds the build flags read from the installed binary that
	// update tries again on reinstall. It is nil when there are none, and it is
	// never read from or written to gup.json.
	Inherited *InheritedBuild `json:"-"`
}

// IsPinned reports whether the package is pinned to a concrete version.
func (p *Package) IsPinned() bool {
	return p.UpdateChannel == UpdateChannelPinned
}

// PinSatisfied reports whether a pinned package's installed version already
// matches its pinned target. The comparison is exact (not ">="), so a pin that
// asks for an older version than the one installed is reported as unsatisfied
// and will be reinstalled at the pinned version.
func (p *Package) PinSatisfied() bool {
	if !p.IsPinned() || p.Version == nil {
		return false
	}
	pinned := strings.TrimSpace(p.PinnedVersion)
	if pinned == "" {
		// An empty pin target is never "satisfied": treat it as a mismatch so an
		// invalid pinned package is surfaced, not silently reported as up-to-date.
		return false
	}
	return strings.TrimSpace(p.Version.Current) == pinned
}

// Version is package version information.
type Version struct {
	// Current(before update) version
	Current string
	// Latest(after update) version
	Latest string
}

// NewVersion return Version instance.
func NewVersion() *Version {
	return &Version{
		Current: "",
		Latest:  "",
	}
}

// SetLatestVer set package latest version.
func (p *Package) SetLatestVer() {
	p.Version.Latest = GetPackageVersion(p.Name)
}

// IsPackageUpToDate checks if the Package (set by the package author) version is up to date.
// Returns true if current >= available.
func (p *Package) IsPackageUpToDate() bool {
	return versionUpToDate(
		strings.TrimPrefix(p.Version.Current, "v"),
		strings.TrimPrefix(p.Version.Latest, "v"),
	)
}

// IsGoUpToDate checks if the Golang runtime version is up to date.
// Returns true if current >= available.
func (p *Package) IsGoUpToDate() bool {
	return goVersionUpToDate(
		p.GoVersion.Current,
		p.GoVersion.Latest,
	)
}

// goVersionUpToDate compares Go toolchain versions.
// Some custom toolchains append non-semver separators (e.g. "X:nodwarf5"),
// so normalize known separators before semver comparison.
func goVersionUpToDate(current, available string) bool {
	current = strings.TrimSpace(current)
	available = strings.TrimSpace(available)
	if current == unknown || available == unknown {
		return false
	}
	// If both strings are exactly the same, treat as up-to-date even when
	// custom tags are not strict semver.
	if current == available {
		return true
	}
	return versionUpToDate(
		normalizeGoVersionForCompare(current),
		normalizeGoVersionForCompare(available),
	)
}

func normalizeGoVersionForCompare(ver string) string {
	ver = strings.TrimSpace(ver)
	ver = strings.TrimPrefix(ver, "go")

	// Toolchain suffixes are not part of the Go release version.
	// This follows cmd/go/internal/gover.FromToolchain semantics.
	if i := strings.IndexAny(ver, "- \t"); i >= 0 {
		ver = ver[:i]
	}

	return ver
}

// versionUpToDate parses versions and compares them.
// Returns true if current >= available.
func versionUpToDate(current, available string) bool {
	if current == unknown || available == unknown {
		return false // unknown version is not up to date
	}

	current, available = toSemver(current), toSemver(available)
	if !semver.IsValid(current) || !semver.IsValid(available) {
		return false // invalid version is not up to date
	}
	return semver.Compare(current, available) >= 0
}

// toSemver rewrites a version as the semver package expects it, so one ordering
// serves module versions and Go toolchain names. A module version only gains
// its "v" back. A Go name such as "1.20" or "1.26rc1" also gains the elements
// it leaves out and the hyphen before the prerelease: "v1.20.0", "v1.26.0-rc1".
// A fourth element, which only a custom toolchain has, is dropped: go1.26.4.1
// counts as go1.26.4, so gup does not rebuild its binaries with the plain one.
// The result of anything that is not a version is not valid semver.
func toSemver(ver string) string {
	core, suffix := strings.TrimPrefix(ver, "v"), ""
	if i := strings.IndexFunc(core, func(r rune) bool { return r != '.' && (r < '0' || r > '9') }); i >= 0 {
		core, suffix = core[:i], core[i:]
	}
	if strings.Contains(core+".", "..") {
		return "" // an element is missing, as in "1.2." or "1..2"
	}
	elems := append(strings.Split(core, "."), "0", "0")
	core = strings.Join(elems[:3], ".")
	if suffix != "" && suffix[0] != '-' && suffix[0] != '+' {
		suffix = "-" + suffix
	}
	return "v" + core + suffix
}

// VersionUpToDate reports whether current is at least available (current >=
// available) under semver, treating "unknown" or unparsable versions as not up
// to date. Any prefix such as "v" must already be stripped by the caller. It is
// the exported entry point the presentation layer uses to decide colorization,
// keeping the version-comparison rule owned by goutil while display lives in the
// cmd layer.
func VersionUpToDate(current, available string) bool {
	return versionUpToDate(current, available)
}

// GoVersionUpToDate compares Go toolchain versions after stripping the "go"
// prefix and custom toolchain suffixes, following Go's own toolchain parsing.
func GoVersionUpToDate(current, available string) bool {
	return goVersionUpToDate(current, available)
}

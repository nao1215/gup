package cmd

import (
	"strings"

	"github.com/nao1215/gup/internal/goutil"
)

// Reasons printed when check and update skip a local build.
const (
	skipLocalBuildCheck  = "local build (devel), no module version to check"
	skipLocalBuildUpdate = "local build (devel), no module version to update to"
)

// isLocalBuild reports whether p was built from local source, as `go install .`
// in a module directory does. The go command records "(devel)" as the version
// of such a binary, so there is no published version to compare it with or to
// install again.
func isLocalBuild(p goutil.Package) bool {
	if p.Version == nil {
		return false
	}
	v := strings.TrimSpace(p.Version.Current)
	return v == develVersion || v == develVersionParen
}

// skipLocalBuild returns the result check and update report for a local build.
// The latest version is set to the current one so that a caller comparing the
// two JSON fields does not read the binary as outdated.
func skipLocalBuild(p goutil.Package, reason string) updateResult {
	v := *p.Version
	v.Latest = v.Current
	p.Version = &v
	return updateResult{pkg: p, skipped: true, skipReason: reason, status: statusSkipped}
}

//nolint:goconst // version literals are clearer inline
package goutil

import "testing"

// The relations a pair of versions can have for gup. orderNone is a pair gup
// refuses to order, so neither side counts as up to date.
const (
	orderLess  = "<"
	orderEqual = "="
	orderNone  = "none"
)

type orderCase struct {
	a, b string
	want string
}

func checkOrder(t *testing.T, upToDate func(current, available string) bool, cases []orderCase) {
	t.Helper()
	for _, tt := range cases {
		wantAB, wantBA := false, false
		switch tt.want {
		case orderLess:
			wantBA = true
		case orderEqual:
			wantAB, wantBA = true, true
		case orderNone:
		default:
			t.Fatalf("unknown relation %q", tt.want)
		}
		if got := upToDate(tt.a, tt.b); got != wantAB {
			t.Errorf("%q %s %q: up to date(a, b) = %v, want %v", tt.a, tt.want, tt.b, got, wantAB)
		}
		if got := upToDate(tt.b, tt.a); got != wantBA {
			t.Errorf("%q %s %q: up to date(b, a) = %v, want %v", tt.a, tt.want, tt.b, got, wantBA)
		}
	}
}

// TestVersionUpToDate_order pins how gup orders the version shapes the go
// command records in a binary and the module proxy answers with. A wrong
// verdict here reinstalls a tool that is current, or downgrades one that is
// ahead of @latest.
func TestVersionUpToDate_order(t *testing.T) {
	t.Parallel()
	checkOrder(t, versionUpToDate, []orderCase{
		// Releases.
		{"1.9.0", "1.10.0", orderLess},
		{"1.2.9", "1.2.10", orderLess},
		{"0.9.9", "1.0.0", orderLess},
		{"9.0.0", "10.0.0", orderLess},
		{"0.0.0", "0.0.1", orderLess},
		{"1.4.7", "1.4.7", orderEqual},
		{"2026.12.22", "2027.1.0", orderLess},
		// A leading v is dropped by the callers, but one that stays is accepted.
		{"v1.4.7", "1.4.7", orderEqual},
		{"v1.4.7", "v1.4.8", orderLess},
		// Missing elements count as zero.
		{"1", "1.0.0", orderEqual},
		{"1.2", "1.2.0", orderEqual},
		{"1.2", "1.2.1", orderLess},
		// Go module versions have no fourth element; one is ignored.
		{"1.4.7.1", "1.4.7", orderEqual},
		// Prereleases come before their release and in numeric order.
		{"1.2.0-rc.1", "1.2.0", orderLess},
		{"1.1.0", "1.2.0-rc.1", orderLess},
		{"1.2.0-rc.2", "1.2.0-rc.10", orderLess},
		{"1.2.0-alpha", "1.2.0-beta", orderLess},
		{"1.2.0-beta.3", "1.2.0-rc.1", orderLess},
		{"1.2.0-rc", "1.2.0-rc.1", orderLess},
		{"1.2.0-rc1", "1.2.0-rc2", orderLess},
		{"1.2.0-alpha", "1.2.0-alpha.beta", orderLess},
		{"1.2.0-beta.1", "1.2.0-beta.1.hotfix", orderLess},
		{"1.2.0-1", "1.2.0-alpha", orderLess},
		{"1.2.0-0", "1.2.0-1", orderLess},
		{"2.0.0-20230101", "2.0.0-alpha", orderLess},
		// Pseudo-versions: no base, after a release, after a prerelease.
		{"0.0.0-20220908165354-f7355b5d2afa", "0.0.0-20230101000000-000000000000", orderLess},
		{"0.0.0-20220908165354-f7355b5d2afa", "0.0.1", orderLess},
		{"1.9.0", "1.9.1-0.20220908165354-f7355b5d2afa", orderLess},
		{"1.9.1-0.20220908165354-f7355b5d2afa", "1.9.1", orderLess},
		{"1.9.1-0.20220908165354-f7355b5d2afa", "1.9.1-0.20220908165355-000000000000", orderLess},
		{"1.2.0-rc.1", "1.2.0-rc.1.0.20240102150405-abcdef123456", orderLess},
		{"1.2.0-rc.1.0.20240102150405-abcdef123456", "1.2.0-rc.2", orderLess},
		{"1.2.0-alpha", "1.2.0-alpha.0.20240102150405-abcdef123456", orderLess},
		// +incompatible and the +dirty mark of a local build do not count.
		{"2.0.0+incompatible", "2.0.0", orderEqual},
		{"2.0.0+incompatible", "3.0.0+incompatible", orderLess},
		{"1.4.7+dirty", "1.4.7", orderEqual},
		{"1.4.7+dirty", "1.4.8", orderLess},
		{"3.1.0-rc.1+incompatible", "3.1.0+incompatible", orderLess},
		{"1.9.1-0.20220908165354-f7355b5d2afa+dirty", "1.9.1-0.20220908165354-f7355b5d2afa", orderEqual},
		// Not versions.
		{unknown, "1.0.0", orderNone},
		{unknown, unknown, orderNone},
		{"", "1.0.0", orderNone},
		{"", "", orderNone},
		{"(devel)", "1.0.0", orderNone},
		{"(devel)", "(devel)", orderNone},
		{"latest", "1.0.0", orderNone},
		{"main", "main", orderNone},
		{".", "1.0.0", orderNone},
		{"1.", "1.0.0", orderNone},
		{"1..2", "1.0.0", orderNone},
		{"1.4.7.", "1.4.7", orderNone},
		{"1.4.7.rc1", "1.4.7", orderNone},
		{"1.4.7..1", "1.4.7", orderNone},
		{"-1.4.7", "1.4.7", orderNone},
		{"1.4.7+", "1.4.7", orderNone},
		{"1.4.7 ", "1.4.7", orderNone},
		{"1.4.7-rc_1", "1.4.7", orderNone},
		{"１.4.7", "1.4.7", orderNone},
		{"f7355b5d2afa", "1.4.7", orderNone},
		{"1.04.7", "1.4.7", orderNone},
	})
}

// TestGoVersionUpToDate_order pins how gup orders Go toolchain names, as
// `go env GOVERSION` prints them and binaries record them, including the
// suffixes of custom and distribution toolchains.
func TestGoVersionUpToDate_order(t *testing.T) {
	t.Parallel()
	checkOrder(t, goVersionUpToDate, []orderCase{
		{"go1.26.3", "go1.26.4", orderLess},
		{"go1.9.7", "go1.10", orderLess},
		{"go1.25.11", "go1.26.0", orderLess},
		{"go1.26.4", "go1.26.4", orderEqual},
		{"go1.26.4", "1.26.4", orderEqual},
		// The first release of a minor had no patch number before Go 1.21.
		{"go1.20", "go1.20.0", orderEqual},
		{"go1.20", "go1.20.1", orderLess},
		// A bare minor from a development build counts as its first release.
		{"go1.31", "go1.31.0", orderEqual},
		{"go1.31rc1", "go1.31", orderLess},
		{"go1.26.4", "go1.31", orderLess},
		{"go1.31-devel_5b2a7e4c1d", "go1.31.0", orderEqual},
		{"go1.26.4", "go1.31-devel_5b2a7e4c1d Mon Dec 21 10:00:00 2026", orderLess},
		// Betas and release candidates come before the release.
		{"go1.18beta1", "go1.18rc1", orderLess},
		{"go1.18beta1", "go1.18beta2", orderLess},
		{"go1.18rc1", "go1.18", orderLess},
		{"go1.26rc1", "go1.26rc2", orderLess},
		{"go1.26rc3", "go1.26.0", orderLess},
		{"go1.25.5", "go1.26rc1", orderLess},
		// Custom toolchains.
		{"go1.25.0-X:nodwarf5", "go1.25.0", orderEqual},
		{"go1.25.0 X:nodwarf5", "go1.25.0", orderEqual},
		{"go1.25.0-X:nodwarf5", "go1.26.0-X:nodwarf5", orderLess},
		{"go1.22.9 (Red Hat 1.22.9-2.el9_5)", "go1.22.9", orderEqual},
		{"go1.18.5b7", "go1.18.5", orderLess},
		{"go1.18.4", "go1.18.5b7", orderLess},
		{"go1.26.4.1", "go1.26.4", orderEqual},
		{"go1.26.4.1", "go1.26.5", orderLess},
		{"go1.26.3", "go1.26.4.1", orderLess},
		{"go1.22.1+corp.3", "go1.22.1", orderEqual},
		{"go1.22.1+corp.3", "go1.22.2", orderLess},
		// Not releases. Identical names still count as up to date.
		{"devel go1.31-5b2a7e4c1d Mon Dec 21 10:00:00 2026", "go1.26.4", orderNone},
		{"devel +5b2a7e4c1d", "devel +5b2a7e4c1d", orderEqual},
		{unknown, "go1.26.4", orderNone},
		{unknown, unknown, orderNone},
		{"", "go1.26.4", orderNone},
		{"go", "go1.26.4", orderNone},
		{"gccgo", "go1.26.4", orderNone},
	})
}

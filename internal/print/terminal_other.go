//go:build !windows

package print

import (
	"os"

	"golang.org/x/term"
)

// isColorTerminal reports whether f is a terminal, which renders escape
// sequences on every system but Windows.
func isColorTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

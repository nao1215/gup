package print

import "os"

// The SGR codes of the foreground colors gup uses.
const (
	sgrRed      = "31"
	sgrGreen    = "32"
	sgrYellow   = "33"
	sgrCyan     = "36"
	sgrHiYellow = "93"
)

// NoColor turns color off for everything gup prints. It starts out as
// startsWithoutColor decides, and --no-color sets it. Stdout alone decides, so the
// messages on stderr are colored exactly when the results on stdout are.
var NoColor = startsWithoutColor() //nolint:gochecknoglobals // one process-wide preference

func startsWithoutColor() bool {
	terminal := isColorTerminal(os.Stdout)
	// Only for its effect on Windows, where a console has to be switched to escape
	// sequences: stderr can be a console while stdout is a Git Bash pipe.
	isColorTerminal(os.Stderr)
	return colorOff(os.Getenv("NO_COLOR"), os.Getenv("TERM"), terminal)
}

// colorOff applies the conventions for opting out of color: a non-empty NO_COLOR
// (https://no-color.org/), a terminal that calls itself dumb, or no terminal.
func colorOff(noColorEnv, termEnv string, terminal bool) bool {
	return noColorEnv != "" || termEnv == "dumb" || !terminal
}

// Green returns s in green, or s itself when color is off.
func Green(s string) string { return colorize(sgrGreen, s) }

// Yellow returns s in yellow, or s itself when color is off.
func Yellow(s string) string { return colorize(sgrYellow, s) }

func colorize(sgr, s string) string {
	if NoColor {
		return s
	}
	return "\x1b[" + sgr + "m" + s + "\x1b[0m"
}

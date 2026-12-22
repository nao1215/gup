package print

import (
	"os"
	"testing"
)

func setNoColor(t *testing.T, off bool) {
	t.Helper()
	old := NoColor
	NoColor = off
	t.Cleanup(func() { NoColor = old })
}

func Test_colorOff(t *testing.T) {
	t.Parallel()
	const xterm = "xterm-256color"
	tests := []struct {
		name     string
		noColor  string
		term     string
		terminal bool
		want     bool
	}{
		{name: "terminal", term: xterm, terminal: true, want: false},
		{name: "terminal without TERM, as in cmd.exe", terminal: true, want: false},
		{name: "not a terminal", term: xterm, terminal: false, want: true},
		{name: "NO_COLOR set", noColor: "1", term: xterm, terminal: true, want: true},
		{name: "NO_COLOR counts by presence, not value", noColor: "0", term: xterm, terminal: true, want: true},
		{name: "dumb terminal", term: "dumb", terminal: true, want: true},
		{name: "TERM names a longer dumb variant", term: "dumb-256color", terminal: true, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := colorOff(tt.noColor, tt.term, tt.terminal); got != tt.want {
				t.Errorf("colorOff(%q, %q, %v) = %v, want %v", tt.noColor, tt.term, tt.terminal, got, tt.want)
			}
		})
	}
}

// The bytes are a contract with whoever reads gup under a pseudo-terminal, so
// they are written out here instead of being built from the constants.
//
//nolint:paralleltest // changes NoColor
func Test_colorize(t *testing.T) {
	setNoColor(t, false)
	for _, tt := range []struct{ got, want string }{
		{Green("v1.0.0"), "\x1b[32mv1.0.0\x1b[0m"},
		{Yellow("v1.0.0"), "\x1b[33mv1.0.0\x1b[0m"},
		{Green(""), "\x1b[32m\x1b[0m"},
		{Green("100%d %s"), "\x1b[32m100%d %s\x1b[0m"},
		{Green("a\nb"), "\x1b[32ma\nb\x1b[0m"},
	} {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
	NoColor = true
	for _, s := range []string{"v1.0.0", "", "100%d"} {
		if got := Green(s); got != s {
			t.Errorf("Green(%q) = %q with color off", s, got)
		}
		if got := Yellow(s); got != s {
			t.Errorf("Yellow(%q) = %q with color off", s, got)
		}
	}
}

//nolint:paralleltest // changes NoColor
func TestPrinter_coloredPrefixes(t *testing.T) {
	setNoColor(t, false)
	var out, errOut writeRecorder
	p := New(&out, &errOut)
	p.exit = func(int) {}
	p.scanln = func(a ...any) (int, error) {
		if s, ok := a[0].(*string); ok {
			*s = "y"
		}
		return 1, nil
	}
	p.Info("info")
	p.Warn("warn")
	p.Err("err")
	p.Hint("hint")
	p.Fatal("fatal")
	if ok, err := p.Question("sure?"); !ok || err != nil {
		t.Fatalf("Question() = %v, %v", ok, err)
	}
	if want := "info\ngup:\x1b[32mCHECK\x1b[0m: sure? [Y/n] "; string(out) != want {
		t.Errorf("stdout = %q, want %q", string(out), want)
	}
	want := "gup:\x1b[33mWARN \x1b[0m: warn\n" +
		"gup:\x1b[93mERROR\x1b[0m: err\n" +
		"gup:\x1b[36mHINT\x1b[0m : hint\n" +
		"gup:\x1b[31mFATAL\x1b[0m: fatal\n"
	if string(errOut) != want {
		t.Errorf("stderr = %q, want %q", string(errOut), want)
	}
}

type writeRecorder []byte

func (w *writeRecorder) Write(b []byte) (int, error) {
	*w = append(*w, b...)
	return len(b), nil
}

func Test_isColorTerminal_rejectsEverythingElse(t *testing.T) {
	t.Parallel()
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(t.TempDir() + string(os.PathSeparator) + "out")
	if err != nil {
		t.Fatal(err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	closed, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, f := range []*os.File{devNull, file, r, w} {
			if err := f.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	for name, f := range map[string]*os.File{
		"null device": devNull, "regular file": file, "pipe": w, "closed file": closed,
		"no file, as in a Windows service": nil,
	} {
		if isColorTerminal(f) {
			t.Errorf("%s counts as a terminal", name)
		}
	}
}

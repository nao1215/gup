package print

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// openNamedPipe returns the writing end of a pipe called name, which is what
// mintty gives the programs it runs.
func openNamedPipe(t *testing.T, name string) *os.File {
	t.Helper()
	path := `\\.\pipe\` + name
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	server, err := windows.CreateNamedPipe(p, windows.PIPE_ACCESS_INBOUND,
		windows.PIPE_TYPE_BYTE|windows.PIPE_WAIT, 1, 4096, 4096, 0, nil)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	client, err := os.OpenFile(path, os.O_WRONLY, 0) //nolint:gosec // a pipe this test just created
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
		if err := windows.CloseHandle(server); err != nil {
			t.Error(err)
		}
	})
	return client
}

func Test_isColorTerminal_namedPipes(t *testing.T) {
	t.Parallel()
	// A pipe name is unique on the machine, and test packages run at once.
	id := fmt.Sprintf("%016x", os.Getpid())
	tests := []struct {
		name string
		want bool
	}{
		{"msys-" + id + "-pty0-to-master", true},
		{"msys-" + id + "-pty0-from-master", true},
		{"cygwin-" + id + "-pty12-to-master", true},
		{"cygwin-" + id + "-pty0-to-master-nat", true},
		{"msys-" + id + "-pty1-to-master-a-b", true},
		{"msys-" + id + "-pipe-0x1", false},
		{"msys-" + id + "-shared-to-master", false},
		{"msys-" + id + "-pty0-to-slave", false},
		{"msys-" + id + "-pty0-via-master", false},
		{"msys-" + id + "-pty0-to-master-", false},
		{"msys-" + id + "-pty0-to", false},
		{"msys2-" + id + "-pty0-to-master", false},
		{"x-msys-" + id + "-pty0-to-master", false},
		{"gup-" + id, false},
		// Close to the longest name Windows allows.
		{"msys-" + id + "-pty0-to-master-" + strings.Repeat("x", 200), true},
		{"gup-" + id + strings.Repeat("x", 220), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := isColorTerminal(openNamedPipe(t, tt.name)); got != tt.want {
				t.Errorf("isColorTerminal() = %v, want %v", got, tt.want)
			}
		})
	}
}

// A console starts out showing escape sequences as text. isColorTerminal has to
// switch it, or gup would print them literally.
func Test_isColorTerminal_enablesConsole(t *testing.T) { //nolint:paralleltest // changes the console of the process
	console, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no console attached: %v", err)
	}
	t.Cleanup(func() {
		if err := console.Close(); err != nil {
			t.Error(err)
		}
	})
	h := windows.Handle(console.Fd())
	var before uint32
	if err := windows.GetConsoleMode(h, &before); err != nil {
		t.Skipf("CONOUT$ is no console: %v", err)
	}
	t.Cleanup(func() {
		if err := windows.SetConsoleMode(h, before); err != nil {
			t.Error(err)
		}
	})
	if err := windows.SetConsoleMode(h, before|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		t.Skipf("this console is in legacy mode: %v", err)
	}
	if err := windows.SetConsoleMode(h, before&^windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		t.Fatal(err)
	}
	if !isColorTerminal(console) {
		t.Fatal("a console does not count as a color terminal")
	}
	var after uint32
	if err := windows.GetConsoleMode(h, &after); err != nil {
		t.Fatal(err)
	}
	if after&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING == 0 {
		t.Error("escape sequences are still off")
	}
}

package print

import (
	"os"
	"regexp"
	"unsafe"

	"golang.org/x/sys/windows"
)

// isColorTerminal reports whether f renders escape sequences: a console that
// accepts them, or the pipe a Git Bash, MSYS2 or Cygwin terminal hands to the
// programs it runs.
func isColorTerminal(f *os.File) bool {
	h := windows.Handle(f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return isMSYSTerminal(h)
	}
	// A console shows escape sequences as text until a program asks for them.
	// Every Windows that Go supports can switch, but a console set to legacy
	// mode refuses, and plain text is what it can show.
	mode |= windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	return windows.SetConsoleMode(h, mode) == nil
}

// msysPipeName matches the pipes that stand in for a terminal under mintty, such
// as \msys-dd50a72ab4668b33-pty0-to-master. Some versions add a suffix.
var msysPipeName = regexp.MustCompile(`^\\(?:msys|cygwin)-[^-]+-pty[^-]*-(?:from|to)-master(?:-[^-]+)*$`)

// isMSYSTerminal reports whether h is such a pipe. The name is the only thing
// that tells it from the pipe of `gup list | more`, which must stay plain.
func isMSYSTerminal(h windows.Handle) bool {
	if kind, err := windows.GetFileType(h); err != nil || kind != windows.FILE_TYPE_PIPE {
		return false
	}
	// FILE_NAME_INFO: the length of the name in bytes, then the name in UTF-16,
	// not terminated. A name that does not fit is an error, and none of these.
	var info struct {
		length uint32
		name   [windows.MAX_PATH]uint16
	}
	err := windows.GetFileInformationByHandleEx(h, windows.FileNameInfo,
		(*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))) //nolint:gosec // the API takes the structure as bytes
	if err != nil {
		return false
	}
	n := min(int(info.length/2), len(info.name)) //nolint:mnd // two bytes per UTF-16 unit
	return msysPipeName.MatchString(windows.UTF16ToString(info.name[:n]))
}

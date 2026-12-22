// Command pipeterm runs a program the way a Windows terminal would that atago's
// pty step cannot be.
//
// Git Bash, MSYS2 and Cygwin terminals (mintty) are not Windows consoles. A
// program started there gets a named pipe called \msys-<hex>-pty<N>-to-master,
// and that name is the only sign that a person is watching. -name creates such a
// pipe. A console on a user's machine starts out showing escape sequences as
// text, while the one atago creates may already accept them. -escapes-off puts
// it into the user's state.
//
// Usage:
//
//	pipeterm -name msys-ID-pty0-to-master [-stdout-only] <command> [args...]
//	pipeterm -escapes-off <command> [args...]
//
// ID stands for a number of this process, since a pipe name is unique on the
// machine. What the command writes to the pipe is copied to pipeterm's stdout.
// With -stdout-only its stderr stays where pipeterm's is. pipeterm exits with
// the command's status.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"golang.org/x/sys/windows"
)

func main() {
	name := flag.String("name", "", `connect the command to this pipe, named without \\.\pipe\`)
	stdoutOnly := flag.Bool("stdout-only", false, "connect only the command's stdout to the pipe")
	escapesOff := flag.Bool("escapes-off", false, "make the console show escape sequences as text first")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "pipeterm: a command is required")
		os.Exit(2)
	}
	if err := run(*name, *stdoutOnly, *escapesOff, flag.Args()); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "pipeterm: %v\n", err)
		os.Exit(1)
	}
}

func run(name string, stdoutOnly, escapesOff bool, args []string) error {
	if escapesOff {
		if err := turnEscapesOff(); err != nil {
			return err
		}
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if name == "" {
		return cmd.Run()
	}

	path := `\\.\pipe\` + strings.Replace(name, "ID", fmt.Sprintf("%016x", os.Getpid()), 1)
	reader, writer, err := namedPipe(path)
	if err != nil {
		return err
	}
	defer reader.Close()
	cmd.Stdout = writer
	if !stdoutOnly {
		cmd.Stderr = writer
	}
	if err := cmd.Start(); err != nil {
		return errors.Join(err, writer.Close())
	}
	// Only the child may hold the writing end, or the copy below never ends.
	if err := writer.Close(); err != nil {
		return err
	}
	_, copyErr := io.Copy(os.Stdout, reader)
	return errors.Join(cmd.Wait(), copyErr)
}

// turnEscapesOff fails when stdout is no console: the scenario would test nothing.
func turnEscapesOff() error {
	h := windows.Handle(os.Stdout.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return fmt.Errorf("stdout is not a console: %w", err)
	}
	return windows.SetConsoleMode(h, mode&^windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
}

func namedPipe(path string) (reader, writer *os.File, err error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, nil, err
	}
	const bufferSize = 64 * 1024
	server, err := windows.CreateNamedPipe(name,
		windows.PIPE_ACCESS_INBOUND|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
		windows.PIPE_TYPE_BYTE|windows.PIPE_WAIT, 1, bufferSize, bufferSize, 0, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("create %s: %w", path, err)
	}
	reader = os.NewFile(uintptr(server), path)
	writer, err = os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("open %s: %w", path, err), reader.Close())
	}
	return reader, writer, nil
}

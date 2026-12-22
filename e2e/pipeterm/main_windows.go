// Command pipeterm runs a program with its output connected to a named pipe
// whose name the caller chooses. Git Bash, MSYS2 and Cygwin terminals (mintty)
// are not Windows consoles: a program started there gets a pipe called
// \msys-<hex>-pty<N>-to-master, and that name is the only sign that a person is
// watching. CI has no mintty window, so this program creates the same pipe.
//
// Usage:
//
//	pipeterm -name msys-ID-pty0-to-master <command> [args...]
//
// ID stands for a number of this process, since a pipe name is unique on the
// machine. What the command writes to stdout and stderr is copied to pipeterm's stdout,
// and pipeterm exits with the command's status.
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
	name := flag.String("name", "", `pipe name, without the \\.\pipe\ prefix`)
	flag.Parse()
	if *name == "" || flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "pipeterm: -name and a command are required")
		os.Exit(2)
	}
	if err := run(`\\.\pipe\`+strings.Replace(*name, "ID", fmt.Sprintf("%016x", os.Getpid()), 1), flag.Args()); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "pipeterm: %v\n", err)
		os.Exit(1)
	}
}

func run(path string, args []string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	const bufferSize = 64 * 1024
	server, err := windows.CreateNamedPipe(name,
		windows.PIPE_ACCESS_INBOUND|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
		windows.PIPE_TYPE_BYTE|windows.PIPE_WAIT, 1, bufferSize, bufferSize, 0, nil)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	reader := os.NewFile(uintptr(server), path)
	defer reader.Close()

	writer, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdout = writer
	cmd.Stderr = writer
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

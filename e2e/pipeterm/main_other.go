//go:build !windows

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "pipeterm: MSYS2 and Cygwin terminals exist on Windows only")
	os.Exit(2)
}

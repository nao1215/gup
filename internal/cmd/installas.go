package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nao1215/gup/internal/binname"
	"github.com/nao1215/gup/internal/goutil"
	"github.com/nao1215/gup/internal/lockfile"
)

// renamedInstallDirPattern names the scratch directory a renamed binary is
// built in. It sits inside $GOBIN, so the final move is a rename on the same
// file system, and its leading dot keeps it out of gup's own listing.
const renamedInstallDirPattern = ".gup-install-*"

// isRenamedBinary reports whether name, a file in $GOBIN, is not the name `go
// install importPath` would give it: the user renamed the binary after
// installing it.
func isRenamedBinary(name, importPath string) bool {
	name = strings.TrimSpace(name)
	if name == "" || importPath == "" {
		return false
	}
	return binname.NormalizeForMatch(name) != binname.NormalizeForMatch(binaryNameFromImportPath(importPath))
}

// installAs runs install so that the result ends up in $GOBIN as name. When
// name is what `go install importPath` writes anyway, install runs as is.
// Otherwise it runs with GOBIN pointed at a scratch directory, and the binary it
// writes there replaces $GOBIN/name; the file named after the import path is
// neither created nor touched.
func installAs(ctx context.Context, name, importPath string, install func(context.Context) error) (err error) {
	if !isRenamedBinary(name, importPath) {
		return install(ctx)
	}
	if !isSafeBinaryName(name) {
		return fmt.Errorf("refusing to install to unsafe binary name %q", name)
	}
	if lockfile.IsReservedName(name) {
		return fmt.Errorf("refusing to install to %s: gup keeps its lock file under that name", name)
	}

	goBin, err := goutil.GoBin()
	if err != nil {
		return fmt.Errorf("can't find installed binaries: %w", err)
	}
	if err := os.MkdirAll(goBin, binDirPerm); err != nil { // #nosec G301 -- a binary directory needs the 0755 that go install uses
		return fmt.Errorf("can't create %s: %w", goBin, err)
	}
	scratch, err := os.MkdirTemp(goBin, renamedInstallDirPattern)
	if err != nil {
		return fmt.Errorf("can't create a build directory in %s: %w", goBin, err)
	}
	defer func() {
		if rmErr := os.RemoveAll(scratch); rmErr != nil {
			err = errors.Join(err, fmt.Errorf("can't remove %s: %w", scratch, rmErr))
		}
	}()

	if err := install(goutil.WithInstallDir(ctx, scratch)); err != nil {
		return err
	}
	built, err := singleFileIn(scratch)
	if err != nil {
		return err
	}
	dest := filepath.Join(goBin, name)
	if err := os.Rename(built, dest); err != nil {
		return fmt.Errorf("can't replace %s: %w", dest, err)
	}
	return nil
}

// singleFileIn returns the one file `go install` wrote into dir.
func singleFileIn(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	if len(files) != 1 {
		return "", fmt.Errorf("expected one binary from go install in %s, found %d", dir, len(files))
	}
	return files[0], nil
}

// localBinaryName turns a name read from gup.json, which may have been written
// on another OS, into the file name for this one: ".exe" is dropped outside
// Windows and added on Windows when missing.
func localBinaryName(name string) string {
	return localBinaryNameFor(name, runtime.GOOS)
}

func localBinaryNameFor(name, goos string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return name
	}
	hasExe := strings.HasSuffix(strings.ToLower(name), exeSuffix)
	switch {
	case goos == goosWindows && !hasExe:
		return name + exeSuffix
	case goos != goosWindows && hasExe:
		return name[:len(name)-len(exeSuffix)]
	default:
		return name
	}
}

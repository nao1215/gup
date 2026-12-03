package goutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	// writableFileMode and writableDirMode are the owner-only modes the dry run
	// temporary tree is reset to before it is removed.
	writableFileMode fs.FileMode = 0o600
	writableDirMode  fs.FileMode = 0o700
)

// GoPaths has $GOBIN and $GOPATH.
type GoPaths struct {
	// GOBIN is $GOBIN, from the environment or `go env`.
	GOBIN string
	// GOPATH is $GOPATH, from the environment or `go env`.
	GOPATH string
	// TmpPath is tmporary path for dry run
	TmpPath string
	// saved holds the environment variables StartDryRunMode changed, as they
	// were before, so EndDryRunMode can put them back.
	saved []savedEnv
}

// savedEnv is an environment variable as it was before dry run changed it.
type savedEnv struct {
	key   string
	value string
	set   bool
}

// NewGoPaths return GoPaths instance.
func NewGoPaths() *GoPaths {
	gobin, gopath := goPaths()
	return &GoPaths{
		GOBIN:  gobin,
		GOPATH: gopath,
	}
}

// StartDryRunMode points GOBIN, and GOPATH when GOBIN is not set, at a temporary
// directory so the binaries are installed there.
//
// GOBIN is set in the environment in both cases: a GOBIN written with
// `go env -w` would otherwise still take the binaries, even when gup could not
// read it.
func (gp *GoPaths) StartDryRunMode() error {
	tmpDir, err := osMkdirTemp("", "")
	if err != nil {
		return err
	}
	gp.TmpPath = tmpDir

	switch {
	case gp.GOBIN != "":
		err = gp.setenv("GOBIN", keyGoBin, tmpDir)
	case gp.GOPATH != "":
		err = gp.setenv("GOPATH", keyGoPath, tmpDir)
		if err == nil {
			err = gp.setenv("GOBIN", keyGoBin, filepath.Join(tmpDir, "bin"))
		}
	default:
		return errors.Join(errors.New("$GOPATH and $GOBIN is not set"), gp.removeTmpDir())
	}
	if err != nil {
		// Avoid leaking the temp dir or a half-changed environment.
		return errors.Join(err, gp.restoreEnv(), gp.removeTmpDir())
	}
	return nil
}

// setenv sets key to value after saving its current state. name is the
// variable's name in the error, which stays the same when tests replace key.
func (gp *GoPaths) setenv(name, key, value string) error {
	old, set := os.LookupEnv(key)
	if err := os.Setenv(key, value); err != nil {
		// Wrap error to avoid OS dependent error message during testing.
		return fmt.Errorf("failed to set %s to env variable. key: %v, value: %v: %w", name, key, value, err)
	}
	gp.saved = append(gp.saved, savedEnv{key: key, value: old, set: set})
	return nil
}

// restoreEnv puts back the environment variables StartDryRunMode changed,
// unsetting the ones that were not set before.
func (gp *GoPaths) restoreEnv() error {
	var errs []error
	for i := len(gp.saved) - 1; i >= 0; i-- {
		e := gp.saved[i]
		var err error
		if e.set {
			err = os.Setenv(e.key, e.value)
		} else {
			err = os.Unsetenv(e.key)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to restore env variable %q: %w", e.key, err))
		}
	}
	gp.saved = nil
	return errors.Join(errs...)
}

// EndDryRunMode restores the environment StartDryRunMode changed and removes
// the temporary directory. The temp dir is always removed, even when restoring
// the environment fails, so a failed restore does not leak the directory (see
// issue #297). Any restore and removal errors are joined into the returned
// error.
func (gp *GoPaths) EndDryRunMode() error {
	restoreErr := gp.restoreEnv()

	var removeErr error
	if err := gp.removeTmpDir(); err != nil {
		removeErr = fmt.Errorf("temporary directory for dry run remains: %w", err)
	}

	return errors.Join(restoreErr, removeErr)
}

// removeTmpDir remove tmporary directory for dry run.
//
// With $GOBIN unset, dry run points $GOPATH at the temporary directory, so
// `go install` extracts the module cache under it, and the go command makes
// every module directory and file read-only. os.RemoveAll cannot unlink an entry
// of a read-only directory (nor a read-only file on Windows), so the write bits
// are restored first, the way `go clean -modcache` does (see issue #488).
func (gp *GoPaths) removeTmpDir() error {
	if gp.TmpPath == "" {
		return nil
	}
	// The walk is scoped to an os.Root so a symlink in the tree can never make the
	// chmod reach outside the temporary directory.
	var cleanupErr error
	if root, err := os.OpenRoot(gp.TmpPath); err == nil {
		walkErr := fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type()&fs.ModeSymlink != 0 {
				return nil
			}
			mode := writableFileMode
			if d.IsDir() {
				mode = writableDirMode
			}
			return root.Chmod(path, mode)
		})
		cleanupErr = errors.Join(walkErr, root.Close())
	} else if !errors.Is(err, fs.ErrNotExist) {
		cleanupErr = err
	}
	return errors.Join(cleanupErr, os.RemoveAll(gp.TmpPath))
}

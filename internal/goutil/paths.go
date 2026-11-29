package goutil

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"io/fs"
	"os"
	"strings"
)

const (
	// writableFileMode and writableDirMode are the owner-only modes the dry run
	// temporary tree is reset to before it is removed.
	writableFileMode fs.FileMode = 0o600
	writableDirMode  fs.FileMode = 0o700
)

// GoPaths has $GOBIN and $GOPATH.
type GoPaths struct {
	// GOBIN is $GOBIN
	GOBIN string
	// GOPATH is $GOPATH
	GOPATH string
	// TmpPath is tmporary path for dry run
	TmpPath string
	// The process environment can differ from a value saved with go env -w.
	previousValue   string
	previouslyUnset bool
}

// NewGoPaths reads the configured GOBIN and Go's workspace path, including go env -w settings.
func NewGoPaths() *GoPaths {
	return &GoPaths{GOBIN: configuredGoBin(), GOPATH: goPath()}
}

func configuredGoBin() string {
	if dir := os.Getenv(keyGoBin); dir != "" {
		return dir
	}
	// Go 1.27 also reports GOPATH/bin for an unset GOBIN. Keep those
	// cases distinct so a GOPATH-only dry run still isolates the module cache.
	out, err := goCommandContext(context.Background(), "env", "-changed", "-json", keyGoBin).Output()
	var settings struct{ GOBIN string }
	if err == nil && json.Unmarshal(out, &settings) == nil {
		return settings.GOBIN
	}
	// Older Go versions lack -changed and report an empty GOBIN by default.
	return goEnvPath(keyGoBin, "")
}

func goPath() string {
	if path := os.Getenv(keyGoPath); path != "" {
		return path
	}
	return goEnvPath(keyGoPath, build.Default.GOPATH)
}

func goEnvPath(key, fallback string) string {
	out, err := goCommandContext(context.Background(), "env", key).Output()
	if err != nil {
		return fallback
	}
	return strings.TrimRight(string(out), "\r\n")
}

func (gp *GoPaths) redirectEnv(key string) error {
	value, ok := os.LookupEnv(key)
	gp.previousValue, gp.previouslyUnset = value, !ok
	return os.Setenv(key, gp.TmpPath)
}

func (gp *GoPaths) restoreEnv(key string) error {
	if gp.previouslyUnset {
		return os.Unsetenv(key)
	}
	return os.Setenv(key, gp.previousValue)
}

// StartDryRunMode change the GOBIN or GOPATH settings to install the binaries in the temporary directory.
func (gp *GoPaths) StartDryRunMode() error {
	tmpDir, err := osMkdirTemp("", "")
	if err != nil {
		return err
	}
	gp.TmpPath = tmpDir

	switch {
	case gp.GOBIN != "":
		if err := gp.redirectEnv(keyGoBin); err != nil {
			// Avoid leaking the temp dir when the env mutation fails.
			err = errors.Join(err, gp.removeTmpDir())
			// Wrap error to avoid OS dependent error message during testing.
			return fmt.Errorf(
				"failed to set GOBIN to env variable. key: %v, value: %v: %w",
				keyGoBin, tmpDir, err,
			)
		}
	case gp.GOPATH != "":
		if err := gp.redirectEnv(keyGoPath); err != nil {
			err = errors.Join(err, gp.removeTmpDir())
			return fmt.Errorf(
				"failed to set GOPATH to env variable. key: %v, value: %v: %w",
				keyGoPath, tmpDir, err,
			)
		}
	default:
		return errors.Join(errors.New("$GOPATH and $GOBIN is not set"), gp.removeTmpDir())
	}
	return nil
}

// EndDryRunMode restore the GOBIN or GOPATH settings and remove the temporary
// directory. The temp dir is always removed, even when restoring the env
// variable fails, so a failed restore does not leak the directory (see issue
// #297). Any restore and removal errors are joined into the returned error.
func (gp *GoPaths) EndDryRunMode() error {
	var restoreErr error
	switch {
	case gp.GOBIN != "":
		if err := gp.restoreEnv(keyGoBin); err != nil {
			// Wrap error to avoid OS dependent error message during testing.
			restoreErr = fmt.Errorf(
				"failed to set GOBIN to env variable. key: %v, value: %v: %w",
				keyGoBin, gp.GOBIN, err,
			)
		}
	case gp.GOPATH != "":
		if err := gp.restoreEnv(keyGoPath); err != nil {
			restoreErr = fmt.Errorf(
				"failed to set GOPATH to env variable. key: %v, value: %v: %w",
				keyGoPath, gp.GOPATH, err,
			)
		}
	default:
		restoreErr = errors.New("$GOPATH and $GOBIN is not set")
	}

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

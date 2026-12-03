package goutil

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"os"
	"path/filepath"
)

// readGoEnv runs `go env -json <keys>` and returns the values by name. The go
// command answers with what it would use itself: the environment first, then
// the `go env -w` file, then its defaults. env, when not nil, is the
// environment the go command runs with, and dir, when not empty, its working
// directory. The error carries the go command's stderr.
func readGoEnv(ctx context.Context, env []string, dir string, keys ...string) (map[string]string, error) {
	var stdout, stderr bytes.Buffer
	cmd := goCommandContext(ctx, append([]string{"env", "-json"}, keys...)...)
	if env != nil {
		cmd.Env = env
	}
	cmd.Dir = dir
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go env failed: %w\n%s", err, stderr.String())
	}
	values := map[string]string{}
	if err := json.Unmarshal(stdout.Bytes(), &values); err != nil {
		return nil, fmt.Errorf("can't parse go env output %q: %w", stdout.String(), err)
	}
	return values, nil
}

// goPaths returns GOBIN and GOPATH as `go install` sees them. A value in the
// environment is used as is; otherwise one `go env` call reads it, so a GOBIN
// or GOPATH set with `go env -w` counts too. When the go command cannot answer,
// GOBIN is unknown and GOPATH falls back to go/build's default.
func goPaths() (gobin, gopath string) {
	gobin, gopath = os.Getenv(keyGoBin), os.Getenv(keyGoPath)
	if gobin != "" && gopath != "" {
		return gobin, gopath
	}
	// The temporary directory keeps a go.mod in the working directory from
	// switching the go command to another toolchain just to answer.
	env, err := readGoEnv(context.Background(), nil, os.TempDir(), keyGoBin, keyGoPath)
	if err != nil {
		if gopath == "" {
			gopath = build.Default.GOPATH
		}
		return gobin, gopath
	}
	if gobin == "" {
		gobin = env[keyGoBin]
	}
	if gopath == "" {
		gopath = env[keyGoPath]
	}
	return gobin, gopath
}

// firstGoPath returns the first entry of a GOPATH list, the one `go install`
// puts binaries under. GOPATH is a list separated by os.PathListSeparator
// (`go help gopath`); empty entries are skipped as go/build does.
func firstGoPath(gopath string) string {
	for _, p := range filepath.SplitList(gopath) {
		if p != "" {
			return p
		}
	}
	return ""
}

// GoBin returns the directory `go install` puts binaries in: GOBIN, or the bin
// directory of the first GOPATH entry. Both may come from the environment or
// from `go env -w`.
func GoBin() (string, error) {
	if gobin := os.Getenv(keyGoBin); gobin != "" {
		return gobin, nil
	}
	gobin, gopath := goPaths()
	if gobin != "" {
		return gobin, nil
	}
	first := firstGoPath(gopath)
	if first == "" {
		return "", errors.New("$GOPATH is not set")
	}
	return filepath.Join(first, "bin"), nil
}

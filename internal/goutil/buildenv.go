package goutil

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const envGoFlags = "GOFLAGS"

// forInstall keeps per-tool settings only where the caller has left Go free
// to choose. GOFLAGS and go env -w apply to imports and updates alike.
func (s BuildSettings) forInstall(ctx context.Context) (BuildSettings, error) {
	if len(s) == 0 {
		return nil, nil
	}
	args := []string{"env", "-json", envGoFlags, "GOENV", "GOHOSTOS", "GOHOSTARCH"}
	for _, key := range slices.Sorted(maps.Keys(s)) {
		if !strings.HasPrefix(key, "-") && SupportedBuildSetting(key, s[key]) {
			args = append(args, key)
		}
	}
	out, err := goCommandContext(ctx, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("read Go build environment: %w", err)
	}
	var current map[string]string
	if err := json.Unmarshal(out, &current); err != nil {
		return nil, fmt.Errorf("read Go build environment: %w", err)
	}
	return s.forGoEnv(current)
}

// GOFLAGS uses Go's quoted words. For repeated options the last value wins.
func callerBuildFlags(flags string) (map[string]string, error) {
	values := make(map[string]string)
	for flags = strings.TrimLeft(flags, goFlagSpaces); flags != ""; flags = strings.TrimLeft(flags, goFlagSpaces) {
		word, rest, ok := nextGoWord(flags)
		if !ok {
			return nil, errors.New("unterminated quote in GOFLAGS")
		}
		name, value, hasValue := strings.Cut(word, "=")
		if !hasValue {
			value = "true"
		}
		values["-"+strings.TrimLeft(name, "-")] = value
		flags = rest
	}
	return values, nil
}

func (s BuildSettings) forGoEnv(current map[string]string) (BuildSettings, error) {
	settings := maps.Clone(s)
	overrides, err := callerBuildFlags(current[envGoFlags])
	if err != nil {
		return nil, err
	}
	for name, value := range overrides {
		delete(settings, name)
		switch name {
		case "-race", "-msan", "-asan":
			enabled, err := strconv.ParseBool(value)
			if err != nil {
				return nil, fmt.Errorf("invalid %s in GOFLAGS: %w", name, err)
			}
			if enabled {
				// Let the go command select cgo and a compatible executable mode.
				delete(settings, cgoEnabledKey)
				delete(settings, buildmodeKey)
			}
		}
	}

	// Go installs a cross-compiled executable under a different name or
	// directory. Never report the selected executable as updated in that case.
	for _, key := range []string{"GOOS", "GOARCH"} {
		host := current["GOHOST"+strings.TrimPrefix(key, "GO")]
		if target := settings[key]; target != "" && target != host {
			return nil, fmt.Errorf("cannot install cross-compiled binaries in GOBIN (%s=%s)", key, target)
		}
		delete(settings, key)
	}

	needConfig := false
	for key, value := range settings {
		if strings.HasPrefix(key, "-") {
			continue
		}
		// The build info always contains CPU and cgo defaults. Avoid replaying
		// a default, an irrelevant architecture, or enabling a missing C compiler.
		if current[key] == value || current[key] == "" || os.Getenv(key) != "" || (key == cgoEnabledKey && value == "1") {
			delete(settings, key)
		} else {
			needConfig = true
		}
	}
	// An explicitly saved default (e.g. GOAMD64=v1) is indistinguishable
	// from an unset variable in the output of go env, even with -changed.
	if path := current["GOENV"]; needConfig && path != "" && path != "off" {
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read Go environment file: %w", err)
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			key, value, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "=")
			if ok && value != "" && !strings.HasPrefix(key, "-") {
				delete(settings, key)
			}
		}
	}
	return settings, nil
}

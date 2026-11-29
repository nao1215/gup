package goutil

import (
	"context"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
)

const (
	osWindows     = "windows"
	cgoEnabledKey = "CGO_ENABLED"
	buildmodeKey  = "-buildmode"
	modeExe       = "exe"
	modePIE       = "pie"
	gcflagsKey    = "-gcflags"
	ldflagsKey    = "-ldflags"
	trimpathKey   = "-trimpath"
)

type buildSettingsKey struct{}

type installSettings struct {
	build  BuildSettings
	binDir string
}

// WithBuildSettings applies per-binary settings and fixes the install destination.
// With an explicit GOBIN, Go rejects cross-compiles instead of writing to a subdirectory.
func WithBuildSettings(ctx context.Context, settings BuildSettings, binDir string) context.Context {
	return context.WithValue(ctx, buildSettingsKey{}, installSettings{build: settings, binDir: binDir})
}

// BuildSettings maps Go build flags and environment variables to their values.
type BuildSettings map[string]string

// SupportedBuildSetting reports whether gup can pass the setting to go install.
func SupportedBuildSetting(key, value string) bool {
	switch key {
	case "GOOS", "GOARCH", "GO386", "GOAMD64", "GOARM", "GOARM64", "GOMIPS",
		"GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM", "-tags":
		return true
	case buildmodeKey:
		return value == modeExe || value == modePIE
	case cgoEnabledKey:
		return value == "0" || value == "1"
	case gcflagsKey:
		return onlyToolFlags(value, "-N", "-l")
	case ldflagsKey:
		return onlyToolFlags(value, "-s", "-w")
	default:
		return false
	}
}

// recordedBuildSettings also reports build options that will fall back to Go
// defaults. VCS stamps and other descriptive metadata need no warning.
func recordedBuildSettings(path string, recorded []debug.BuildSetting) (BuildSettings, []string) {
	settings := make(BuildSettings)
	var skipped []string
	var trimmed bool
	for _, s := range recorded {
		switch {
		case s.Key == trimpathKey:
			// Go hides linker settings in trimmed binaries. Only the caller
			// controls whether the next build also trims paths.
			trimmed = s.Value == "true"
		case SupportedBuildSetting(s.Key, s.Value):
			settings[s.Key] = s.Value
		case s.Key == "-compiler" && s.Value == "gc":
		case s.Value != "" && (strings.HasPrefix(s.Key, "-") || strings.HasPrefix(s.Key, "CGO_") ||
			s.Key == "GOEXPERIMENT" || s.Key == "GOFIPS140"):
			skipped = append(skipped, s.Key)
		}
	}
	if trimmed && !slices.ContainsFunc(recorded, func(s debug.BuildSetting) bool {
		return s.Key == ldflagsKey
	}) {
		if flags := elfStripFlags(path); flags != "" {
			settings[ldflagsKey] = flags
		}
		skipped = append(skipped, "-ldflags (Go omits the original flags with -trimpath)")
	}
	defaultMode := modeExe
	switch settings["GOOS"] {
	case "darwin", "ios", osWindows, "android":
		defaultMode = modePIE
	}
	if defaultMode == modePIE && settings[buildmodeKey] == modeExe {
		// Go also records "exe" for its default mode on systems that link
		// executables as PIE. Replaying it literally would turn off PIE.
		pie, err := linkedAsPIE(path, settings["GOOS"])
		if err != nil {
			delete(settings, buildmodeKey)
			skipped = append(skipped, buildmodeKey)
		} else if pie {
			settings[buildmodeKey] = modePIE
		}
	}
	if settings[buildmodeKey] == defaultMode {
		delete(settings, buildmodeKey)
	}
	return settings, skipped
}

// elfStripFlags recovers the stripping visible in an ELF executable. A missing
// symbol table alone doesn't imply -s because Go's -s also disables DWARF.
func elfStripFlags(path string) string {
	f, err := elf.Open(path)
	if err != nil {
		return ""
	}
	hasDWARF := f.Section(".debug_info") != nil || f.Section(".zdebug_info") != nil
	hasSymbols := f.SectionByType(elf.SHT_SYMTAB) != nil
	if err := f.Close(); err != nil || hasDWARF {
		return ""
	}
	if hasSymbols {
		return "-w"
	}
	return "-s -w"
}

// linkedAsPIE checks the executable format on targets where the Go default is PIE.
func linkedAsPIE(path, goos string) (pie bool, err error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	switch goos {
	case "darwin", "ios":
		m, err := macho.NewFile(f)
		if err == nil {
			return m.Flags&macho.FlagPIE != 0, nil
		}
		// buildinfo.ReadFile reads the first architecture of a universal binary.
		fat, err := macho.NewFatFile(f)
		if err != nil {
			return false, err
		}
		return fat.Arches[0].Flags&macho.FlagPIE != 0, nil
	case osWindows:
		p, err := pe.NewFile(f)
		if err != nil {
			return false, err
		}
		switch h := p.OptionalHeader.(type) {
		case *pe.OptionalHeader32:
			return h.DllCharacteristics&pe.IMAGE_DLLCHARACTERISTICS_DYNAMIC_BASE != 0, nil
		case *pe.OptionalHeader64:
			// The Go linker sets DYNAMIC_BASE even for a non-PIE arm64
			// executable. HIGH_ENTROPY_VA distinguishes its PIE builds.
			if p.Machine == pe.IMAGE_FILE_MACHINE_ARM64 {
				return h.DllCharacteristics&pe.IMAGE_DLLCHARACTERISTICS_HIGH_ENTROPY_VA != 0, nil
			}
			return h.DllCharacteristics&pe.IMAGE_DLLCHARACTERISTICS_DYNAMIC_BASE != 0, nil
		default:
			return false, fmt.Errorf("unexpected PE optional header %T", h)
		}
	default: // Android uses ELF.
		e, err := elf.NewFile(f)
		if err != nil {
			return false, err
		}
		return e.Type == elf.ET_DYN, nil
	}
}

// Portable keeps flags that can travel with a tool to a different host.
func (s BuildSettings) Portable() BuildSettings {
	if len(s) == 0 {
		return s // Keep an explicit empty override distinct from a missing entry.
	}
	settings := make(BuildSettings)
	for _, key := range []string{"-tags", gcflagsKey, ldflagsKey} {
		if value := s[key]; value != "" {
			settings[key] = value
		}
	}
	if len(settings) == 0 {
		return nil
	}
	return settings
}

// installBuildSettings turns settings into go install arguments and environment
// overrides. The caller adds the package as the final argument.
func installBuildSettings(ctx context.Context) (args, env []string, err error) {
	args = []string{"install"}
	install, ok := ctx.Value(buildSettingsKey{}).(installSettings)
	if !ok {
		return args, nil, nil
	}
	env = append(env, keyGoBin+"="+install.binDir)
	settings, err := install.build.forInstall(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, key := range slices.Sorted(maps.Keys(settings)) {
		value := settings[key]
		if !SupportedBuildSetting(key, value) {
			continue
		}
		if strings.HasPrefix(key, "-") {
			args = append(args, key+"="+value)
		} else {
			env = append(env, key+"="+value)
		}
	}
	return args, env, nil
}

// nextGoWord follows the quoting rules Go uses for GOFLAGS and tool flags.
// The caller strips leading whitespace.
func nextGoWord(value string) (word, rest string, ok bool) {
	if value[0] == '\'' || value[0] == '"' {
		return strings.Cut(value[1:], value[:1])
	}
	end := strings.IndexAny(value, goFlagSpaces)
	if end < 0 {
		return value, "", true
	}
	return value[:end], value[end:], true
}

const goFlagSpaces = " \t\r\n"

// Compiler and linker options can name programs and files. Keep the whole
// setting only when every switch is known, including the common all= form.
func onlyToolFlags(value, first, second string) bool {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "-") {
		pattern, flags, ok := strings.Cut(value, "=")
		if !ok || strings.TrimSpace(pattern) != "all" {
			return false
		}
		value = flags
	}
	// Go splits on ASCII whitespace. A quote at the start of a word
	// consumes through the matching quote, with no escape processing.
	found := false
	for value = strings.TrimLeft(value, goFlagSpaces); value != ""; value = strings.TrimLeft(value, goFlagSpaces) {
		flag, rest, ok := nextGoWord(value)
		if !ok || (flag != first && flag != second) {
			return false
		}
		value = rest
		found = true
	}
	return found
}

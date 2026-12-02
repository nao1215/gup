package goutil

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
)

// InheritedBuild holds the build flags that update, migrate and import pass to
// `go install` again for one binary (issue #579). update and migrate read them
// from the installed binary; import reads them from the "build" entry of
// gup.json, and export writes that entry from the binary.
//
// It keeps -tags, -trimpath, and -ldflags/-gcflags made only of -s/-w and
// -N/-l, which Go records only when someone set them. Go records GOOS, GOARCH,
// the CPU level (GOAMD64 and friends), CGO_ENABLED, -buildmode and -compiler
// for every build, so a recorded value can't be told from a default; those are
// left to the caller's environment as before. -X and -buildid are left out:
// replayed on a new release, a fixed -X prints the old version string and a
// fixed -buildid gives two versions the same ID. The same list limits what a
// gup.json can ask for, so nothing in a file a user receives becomes any other
// compiler or linker argument.
//
// If the build with these flags fails, the ordinary install runs without them.
type InheritedBuild struct {
	importPath string
	// goos and goarch are the target the binary was built for. They are empty
	// for flags read from gup.json, which apply on any target.
	goos   string
	goarch string
	spec   BuildSpec
}

// BuildSpec is the set of build flags gup carries over, in the shape of the
// "build" entry of gup.json.
type BuildSpec struct {
	// Tags is the -tags list, each tag made of letters, digits, '_' and '.'.
	Tags []string
	// Trimpath is -trimpath.
	Trimpath bool
	// Ldflags is -ldflags, made only of "-s" and "-w".
	Ldflags []string
	// Gcflags is -gcflags, made only of "-N" and "-l".
	Gcflags []string
}

// IsZero reports whether s asks for no flag.
func (s BuildSpec) IsZero() bool {
	return len(s.Tags) == 0 && !s.Trimpath && len(s.Ldflags) == 0 && len(s.Gcflags) == 0
}

// validate reports the first value outside what gup carries over.
func (s BuildSpec) validate() error {
	for _, tag := range s.Tags {
		if !buildTagRegex.MatchString(tag) {
			return fmt.Errorf("build tag %q is not made of letters, digits, '_' and '.'", tag)
		}
	}
	if _, ok := onlyWords(strings.Join(s.Ldflags, " "), "-s", "-w"); !ok && len(s.Ldflags) > 0 {
		return fmt.Errorf("ldflags %q may contain only \"-s\" and \"-w\"", s.Ldflags)
	}
	if _, ok := onlyWords(strings.Join(s.Gcflags, " "), "-N", "-l"); !ok && len(s.Gcflags) > 0 {
		return fmt.Errorf("gcflags %q may contain only \"-N\" and \"-l\"", s.Gcflags)
	}
	return nil
}

// flags returns the go command flags for s, in the order Go records them.
func (s BuildSpec) flags() []inheritedFlag {
	var flags []inheritedFlag
	if len(s.Gcflags) > 0 {
		flags = append(flags, inheritedFlag{name: "gcflags", arg: "-gcflags=" + strings.Join(s.Gcflags, " ")})
	}
	if len(s.Ldflags) > 0 {
		flags = append(flags, inheritedFlag{name: "ldflags", arg: "-ldflags=" + strings.Join(s.Ldflags, " ")})
	}
	if len(s.Tags) > 0 {
		flags = append(flags, inheritedFlag{name: "tags", arg: "-tags=" + strings.Join(s.Tags, ",")})
	}
	if s.Trimpath {
		flags = append(flags, inheritedFlag{name: "trimpath", arg: "-trimpath"})
	}
	return flags
}

// nilIfEmpty returns nil for an empty slice and s otherwise.
func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

// args returns the go command arguments for s, in the order of flags.
func (s BuildSpec) args() []string {
	flags := s.flags()
	if len(flags) == 0 {
		return nil
	}
	args := make([]string, 0, len(flags))
	for _, f := range flags {
		args = append(args, f.arg)
	}
	return args
}

// Equal reports whether s and o ask for the same flags. The order of tags does
// not matter.
func (s BuildSpec) Equal(o BuildSpec) bool {
	sortedTags := func(tags []string) []string {
		c := slices.Clone(tags)
		slices.Sort(c)
		return c
	}
	return s.Trimpath == o.Trimpath &&
		slices.Equal(sortedTags(s.Tags), sortedTags(o.Tags)) &&
		slices.Equal(s.Ldflags, o.Ldflags) &&
		slices.Equal(s.Gcflags, o.Gcflags)
}

// Spec returns the flags b carries. It is the zero BuildSpec for a nil b.
func (b *InheritedBuild) Spec() BuildSpec {
	if b == nil {
		return BuildSpec{}
	}
	return b.spec
}

// inheritedFlag is one flag to pass on the command line. name is the flag name
// without dashes ("tags"), arg is the full argument ("-tags=netgo,osusergo").
type inheritedFlag struct {
	name string
	arg  string
}

// buildTagRegex limits the tags gup replays to letters, digits, '_' and '.'.
var buildTagRegex = regexp.MustCompile(`^[A-Za-z0-9_.]+$`)

// newInheritedBuild returns the inheritable flags recorded in a binary's build
// settings. It returns nil when there are none or when GOOS or GOARCH is
// missing, since the target is needed to tell whether the flags still apply.
// importPath ties the flags to the binary they were read from; when update
// follows a module rename it moves them with ForImportPath. A recorded value outside what gup carries over is
// skipped, not an error: the binary is not wrong to have it.
func newInheritedBuild(importPath string, settings []debug.BuildSetting) *InheritedBuild {
	b := &InheritedBuild{importPath: importPath}
	for _, s := range settings {
		switch s.Key {
		case "GOOS":
			b.goos = s.Value
		case "GOARCH":
			b.goarch = s.Value
		case "-tags":
			if validBuildTags(s.Value) {
				b.spec.Tags = strings.Split(s.Value, ",")
			}
		case "-trimpath":
			b.spec.Trimpath = s.Value == "true"
		case "-ldflags":
			if v, ok := onlyWords(s.Value, "-s", "-w"); ok {
				b.spec.Ldflags = strings.Fields(v)
			}
		case "-gcflags":
			if v, ok := onlyWords(s.Value, "-N", "-l"); ok {
				b.spec.Gcflags = strings.Fields(v)
			}
		}
	}
	if b.spec.IsZero() || b.goos == "" || b.goarch == "" {
		return nil
	}
	return b
}

// ForImportPath returns a copy of b for importPath. update uses it when it
// follows a module rename, so the renamed tool is built with the same flags
// (and warned about if they no longer build). It returns nil for a nil b.
func (b *InheritedBuild) ForImportPath(importPath string) *InheritedBuild {
	if b == nil {
		return nil
	}
	c := *b
	c.importPath = importPath
	return &c
}

// NewInheritedBuildFromConfig returns the flags in a gup.json "build" entry
// for importPath. It returns nil for an entry that asks for nothing, and an
// error for a value outside what gup carries over, so a hand-edited file can't
// pass other arguments to the go command.
func NewInheritedBuildFromConfig(importPath string, s BuildSpec) (*InheritedBuild, error) {
	// An empty list means the same as a missing one; keep one form so a file
	// written and read again compares equal.
	s.Tags, s.Ldflags, s.Gcflags = nilIfEmpty(s.Tags), nilIfEmpty(s.Ldflags), nilIfEmpty(s.Gcflags)
	if err := s.validate(); err != nil {
		return nil, err
	}
	if s.IsZero() {
		return nil, nil //nolint:nilnil // no flags is not an error
	}
	return &InheritedBuild{importPath: importPath, spec: s}, nil
}

// validBuildTags reports whether every comma-separated tag matches buildTagRegex.
func validBuildTags(v string) bool {
	if v == "" {
		return false
	}
	for tag := range strings.SplitSeq(v, ",") {
		if !buildTagRegex.MatchString(tag) {
			return false
		}
	}
	return true
}

// onlyWords reports whether v is a non-empty, space-separated list made only of
// the allowed words, and returns it normalized to single spaces. Anything else
// (a package pattern such as "all=-N", another linker switch, quoting) rejects
// the whole flag.
func onlyWords(v string, allowed ...string) (string, bool) {
	words := strings.Fields(v)
	if len(words) == 0 {
		return "", false
	}
	for _, w := range words {
		if !slices.Contains(allowed, w) {
			return "", false
		}
	}
	return strings.Join(words, " "), true
}

// inheritedBuildKey is the context key for the flags to try on install.
type inheritedBuildKey struct{}

// inheritAttempt is what WithInheritedBuild stores: the flags to try, and the
// flags the last install had to leave out because the build with them failed.
// Each call of WithInheritedBuild makes a new one, so concurrent updates of
// different binaries never share it.
type inheritAttempt struct {
	build   *InheritedBuild
	dropped []string
}

// WithInheritedBuild returns a copy of ctx asking InstallWithContext to try the
// flags recorded in p's binary first. It returns ctx unchanged when there are
// none, so a binary built without flags is installed exactly as before.
func WithInheritedBuild(ctx context.Context, p Package) context.Context {
	if p.Inherited == nil {
		return ctx
	}
	return context.WithValue(ctx, inheritedBuildKey{}, &inheritAttempt{build: p.Inherited})
}

// DroppedInheritedFlags returns the recorded flags that the last install under
// ctx left out because the build with them failed. It is empty when the flags
// were used or there were none. Call it only after the install succeeded; on
// failure the install error is what to report.
func DroppedInheritedFlags(ctx context.Context) []string {
	a, ok := ctx.Value(inheritedBuildKey{}).(*inheritAttempt)
	if !ok || a == nil {
		return nil
	}
	return a.dropped
}

// InheritedFlags returns the flags ctx asks InstallWithContext to try for
// importPath, before GOFLAGS is taken into account, or nil when there are none.
func InheritedFlags(ctx context.Context, importPath string) []string {
	a := inheritedBuild(ctx, importPath)
	if a == nil {
		return nil
	}
	return a.build.spec.args()
}

// inheritedBuild returns the attempt stored by WithInheritedBuild when its
// flags belong to importPath.
func inheritedBuild(ctx context.Context, importPath string) *inheritAttempt {
	a, ok := ctx.Value(inheritedBuildKey{}).(*inheritAttempt)
	if !ok || a == nil || a.build.importPath != importPath {
		return nil
	}
	return a
}

// goEnvForInherit is the part of `go env` that decides which recorded flags
// still apply.
type goEnvForInherit struct {
	GOFLAGS string
	GOOS    string
	GOARCH  string
}

// inheritedArgs returns the flags to add to `go install`, or nil when none
// apply. It asks the go command, with the same environment the install will
// use, for the effective GOFLAGS (environment and `go env -w`) and target:
//   - flags read from a binary built for another target are not used, so it
//     is rebuilt for this machine exactly as before (flags from gup.json have
//     no target and always apply);
//   - a flag the caller names in GOFLAGS, even with an empty value such as
//     -tags=, is left out, since on the command line it would override GOFLAGS.
//
// Any failure to read or parse the environment means "no flags".
func inheritedArgs(ctx context.Context, b *InheritedBuild, env []string) []string {
	probe := goCommandContext(ctx, "env", "-json", "GOFLAGS", "GOOS", "GOARCH")
	if env != nil {
		probe.Env = env
	}
	out, err := probe.Output()
	if err != nil {
		return nil
	}
	var cur goEnvForInherit
	if err := json.Unmarshal(out, &cur); err != nil {
		return nil
	}
	if b.goos != "" && (cur.GOOS != b.goos || cur.GOARCH != b.goarch) {
		return nil
	}
	named, ok := goflagsNames(cur.GOFLAGS)
	if !ok {
		return nil
	}
	var args []string
	for _, f := range b.spec.flags() {
		if !named[f.name] {
			args = append(args, f.arg)
		}
	}
	return args
}

// goflagsNames returns the flag names in a GOFLAGS value. It follows the go
// command's splitting rule: words are separated by spaces, and a word that
// starts with a quote runs to the matching quote. ok is false for an
// unterminated quote, which `go install` rejects as well.
func goflagsNames(goflags string) (names map[string]bool, ok bool) {
	names = map[string]bool{}
	const spaces = " \t\r\n"
	s := strings.TrimLeft(goflags, spaces)
	for s != "" {
		var word string
		if s[0] == '\'' || s[0] == '"' {
			end := strings.IndexByte(s[1:], s[0])
			if end < 0 {
				return nil, false
			}
			word, s = s[1:1+end], s[2+end:]
		} else {
			end := strings.IndexAny(s, spaces)
			if end < 0 {
				end = len(s)
			}
			word, s = s[:end], s[end:]
		}
		name, _, _ := strings.Cut(strings.TrimLeft(word, "-"), "=")
		if name != "" {
			names[name] = true
		}
		s = strings.TrimLeft(s, spaces)
	}
	return names, true
}

// tryInheritedInstall runs `go install <inherited flags> path@version` when ctx
// carries flags for importPath that still apply. ok reports whether that
// install succeeded; flags are the flags it ran with, nil when it did not run.
// On !ok the caller runs the ordinary install, so a recorded flag that no
// longer builds (an upstream that retired a tag, say) leaves the update as it
// is today. A failed attempt prints nothing (Stdout and Stderr stay nil) and
// records its flags for DroppedInheritedFlags.
func tryInheritedInstall(ctx context.Context, importPath, version string, env []string) (ok bool, flags []string) {
	a := inheritedBuild(ctx, importPath)
	if a == nil {
		return false, nil
	}
	a.dropped = nil
	flags = inheritedArgs(ctx, a.build, env)
	if len(flags) == 0 {
		return false, nil
	}
	args := append(append([]string{"install"}, flags...), importPath+"@"+version)
	cmd := goCommandContext(ctx, args...)
	if env != nil {
		cmd.Env = env
	}
	if err := cmd.Run(); err != nil {
		a.dropped = flags
		return false, flags
	}
	return true, flags
}

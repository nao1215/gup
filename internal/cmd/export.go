package cmd

import (
	"github.com/nao1215/gup/internal/config"
	"github.com/nao1215/gup/internal/configstate"
	"github.com/nao1215/gup/internal/goutil"
	"github.com/nao1215/gup/internal/pkgselect"
	"github.com/nao1215/gup/internal/print"
	"github.com/spf13/cobra"
)

func newExportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export installed binaries and their versions under $GOPATH/bin or $GOBIN to gup.json",
		Long: `Export installed binaries and their versions under $GOPATH/bin or $GOBIN to gup.json.

Use export/import if you want to install the same Go binaries
across multiple systems. This sub-command writes gup.json
(default: $XDG_CONFIG_HOME/gup/gup.json), and the target system can
apply it with 'gup import'. A binary's -tags, -trimpath and -s/-w or -N/-l
flags are written to its entry's "build"; the file stays schema 1 or 2.`,
		Example: `  gup export
  gup export --output > gup.json`,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		Run: func(cmd *cobra.Command, args []string) {
			p := printerFor(cmd)
			OsExit(withStateLock(p, cmd, args, cmdNameExport, func() int {
				return export(p, cmd, args)
			}))
		},
	}
	cmd.Flags().BoolP("output", "o", false, "print command path information at STDOUT")
	cmd.Flags().StringP("file", "f", "", "specify gup.json file path to export")
	mustMarkFileFlagAsJSON(cmd)

	return cmd
}

func export(p *print.Printer, cmd *cobra.Command, _ []string) int {
	// export only reads local build info from $GOBIN and writes gup.json; it never
	// invokes the Go toolchain, so it must not fail when 'go' is absent (mirrors
	// 'gup unpin').
	output, err := getFlagBool(cmd, "output")
	if err != nil {
		p.Err(err)
		return 1
	}
	explicit, err := getFlagString(cmd, "file")
	if err != nil {
		p.Err(err)
		return 1
	}
	// The same resolution the state lock was taken from, symlink and all: see
	// resolveExportPath. Resolving again here could follow a link that has been
	// repointed since, sending the write to a file this command holds no lock on.
	confPaths, err := resolveExportPath(cmd, explicit)
	if err != nil {
		p.Err(err)
		return 1
	}
	configPath := confPaths.write

	pkgs, err := pkgselect.PackageInfo(p)
	if err != nil {
		p.Err(err)
		return 1
	}
	pkgs = validPkgInfo(p, pkgs)
	// Saved channels are read from the same file export writes to, so exporting
	// back to an alternate config passed with --file round-trips safely instead
	// of resetting that file's channels to @latest from the canonical config
	// (#341). configPath is the resolved destination: the explicit --file when
	// given, otherwise the canonical user-level config, so the default (no --file)
	// behavior of reading channels from the canonical config is unchanged.
	channelSource := confPaths.readTarget
	// A malformed channel-source config must fail fast instead of silently
	// exporting every package as @latest, which would drop intentionally pinned
	// channels such as @main from the written gup.json (#369).
	confPkgs, err := configstate.ReadFileIfExists(channelSource)
	if err != nil {
		p.Err(err)
		return 1
	}
	pkgs = configstate.ApplySavedChannels(pkgs, confPkgs)

	// An empty-but-valid environment is a normal first-run condition, not an
	// error (#350): export still succeeds and writes an empty configuration.
	if len(pkgs) == 0 {
		p.Warn(emptyEnvMessage + "; exporting an empty configuration")
	}

	if output {
		err = outputConfig(p, pkgs)
	} else {
		err = writeConfigFile(confPaths.writeTarget, pkgs)
	}
	if err != nil {
		p.Err(err)
		return 1
	}
	if !output {
		p.Info("Export " + configPath)
	}
	return 0
}

func outputConfig(p *print.Printer, pkgs []goutil.Package) error {
	return config.WriteConfFile(p.Out(), pkgs)
}

func validPkgInfo(p *print.Printer, pkgs []goutil.Package) []goutil.Package {
	result := []goutil.Package{}
	for _, v := range pkgs {
		if v.ImportPath == "" {
			p.Warn("can't get '" + v.Name + "' package path information. old go version binary")
			continue
		}
		if isLocalBuild(v) {
			// The entry is still written, as "latest", so that import on another
			// machine installs the published module if there is one.
			p.Warn(v.Name + " is a local build (devel); gup.json records it as latest, which installs " +
				v.ImportPath + " from the module proxy, not from your local source")
		}
		result = append(result, goutil.Package{Name: v.Name, ImportPath: v.ImportPath, Version: v.Version, Inherited: v.Inherited})
	}
	return result
}

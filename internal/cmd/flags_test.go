package cmd

import (
	"testing"
	"time"

	"github.com/nao1215/gup/internal/print"
	"github.com/spf13/cobra"
)

// Test_applyColorPreference verifies that color is disabled by the --no-color
// flag or a non-empty NO_COLOR environment variable, and left untouched
// otherwise (issue #309).
func Test_applyColorPreference(t *testing.T) {
	tests := []struct {
		name       string
		noColor    bool
		noColorEnv string
		want       bool
	}{
		{name: "flag true disables color", noColor: true, noColorEnv: "", want: true},
		{name: "NO_COLOR=1 disables color", noColor: false, noColorEnv: "1", want: true},
		{name: "non-empty NO_COLOR disables color", noColor: false, noColorEnv: "0", want: true},
		{name: "flag false and empty NO_COLOR keeps color", noColor: false, noColorEnv: "", want: false},
		{name: "flag and NO_COLOR both set disable color", noColor: true, noColorEnv: "1", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldNoColor := print.NoColor
			print.NoColor = false
			t.Cleanup(func() { print.NoColor = oldNoColor })
			t.Setenv("NO_COLOR", tt.noColorEnv)

			applyColorPreference(tt.noColor)

			if print.NoColor != tt.want {
				t.Errorf("applyColorPreference(%v) with NO_COLOR=%q: print.NoColor=%v, want %v",
					tt.noColor, tt.noColorEnv, print.NoColor, tt.want)
			}
		})
	}
}

// Test_rootCmd_noColorFlag_disablesColorViaExecute verifies the --no-color
// persistent flag is inherited by subcommands and applied through the root
// PersistentPreRunE (issue #309).
func Test_rootCmd_noColorFlag_disablesColorViaExecute(t *testing.T) {
	oldNoColor := print.NoColor
	print.NoColor = false
	t.Setenv("NO_COLOR", "") // ensure the env var does not interfere
	t.Cleanup(func() { print.NoColor = oldNoColor })

	// `gup version` prints via the production Printer (os.Stdout); helper_runGup
	// redirects and drains the real OS streams so the output is suppressed.
	if _, err := helper_runGup(t, []string{testCmdGup, "version", "--no-color"}); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	if !print.NoColor {
		t.Error("`gup version --no-color` should disable color via the root PersistentPreRunE")
	}
}

func TestGetFlagBool(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		cmd.Flags().Bool("test", true, "")
		v, err := getFlagBool(cmd, "test")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !v {
			t.Errorf("got %v, want true", v)
		}
	})

	t.Run("error", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		_, err := getFlagBool(cmd, "no-such-flag")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestGetFlagInt(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		cmd.Flags().Int("jobs", 4, "")
		v, err := getFlagInt(cmd, "jobs")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if v != 4 {
			t.Errorf("got %d, want 4", v)
		}
	})

	t.Run("error", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		_, err := getFlagInt(cmd, "no-such-flag")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestGetFlagString(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		cmd.Flags().String("input", "foo.conf", "")
		v, err := getFlagString(cmd, "input")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if v != "foo.conf" {
			t.Errorf("got %q, want %q", v, "foo.conf")
		}
	})

	t.Run("error", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		_, err := getFlagString(cmd, "no-such-flag")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestGetFlagStringSlice(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		cmd.Flags().StringSlice("exclude", []string{"a", "b"}, "")
		v, err := getFlagStringSlice(cmd, "exclude")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(v) != 2 || v[0] != "a" || v[1] != "b" {
			t.Errorf("got %v, want [a b]", v)
		}
	})

	t.Run("error", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		_, err := getFlagStringSlice(cmd, "no-such-flag")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestGetTimeoutFlag(t *testing.T) {
	t.Parallel()

	t.Run("default is disabled (no timeout)", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		addTimeoutFlag(cmd)
		v, err := getTimeoutFlag(cmd)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// The default must be 0 so a slow "go install" is never killed
		// (issue #318). This restores the pre-v1.3.0 behavior.
		if v != 0 {
			t.Errorf("default timeout should be 0 (disabled), got %v", v)
		}
	})

	t.Run("zero disables the timeout", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		addTimeoutFlag(cmd)
		if err := cmd.Flags().Set(timeoutFlagName, "0"); err != nil {
			t.Fatal(err)
		}
		v, err := getTimeoutFlag(cmd)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if v != 0 {
			t.Errorf("got %v, want 0", v)
		}
	})

	t.Run("custom positive value", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		addTimeoutFlag(cmd)
		if err := cmd.Flags().Set(timeoutFlagName, "90s"); err != nil {
			t.Fatal(err)
		}
		v, err := getTimeoutFlag(cmd)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if v != 90*time.Second {
			t.Errorf("got %v, want 90s", v)
		}
	})

	t.Run("negative value is rejected", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		addTimeoutFlag(cmd)
		if err := cmd.Flags().Set(timeoutFlagName, "-1s"); err != nil {
			t.Fatal(err)
		}
		if _, err := getTimeoutFlag(cmd); err == nil {
			t.Fatal("expected error for negative timeout, got nil")
		}
	})

	t.Run("missing flag", func(t *testing.T) {
		t.Parallel()
		cmd := &cobra.Command{}
		if _, err := getTimeoutFlag(cmd); err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

// TestMustRegisterFlagCompletion_panicsOnUnknownFlag covers the panic guard that
// fires when a completion function is attached to a flag that does not exist -
// a build-time programmer error, surfaced as a panic rather than a silent noop.
func TestMustRegisterFlagCompletion_panicsOnUnknownFlag(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("mustRegisterFlagCompletion() did not panic for an unknown flag")
		}
	}()
	mustRegisterFlagCompletion(&cobra.Command{}, "no-such-flag",
		func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveNoFileComp
		})
}

// TestMustMarkFileFlagAsJSON_panicsOnMissingFileFlag covers the panic guard that
// fires when the shared --file flag has not been registered.
func TestMustMarkFileFlagAsJSON_panicsOnMissingFileFlag(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("mustMarkFileFlagAsJSON() did not panic when --file is absent")
		}
	}()
	mustMarkFileFlagAsJSON(&cobra.Command{})
}

// TestAddTimeoutFlag_completion covers every command that carries the shared
// --timeout flag. A duration is not a path, so cobra's default file completion
// must be suppressed for its value.
func TestAddTimeoutFlag_completion(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		cmd  *cobra.Command
	}{
		{name: "update", cmd: newUpdateCmd()},
		{name: "check", cmd: newCheckCmd()},
		{name: "import", cmd: newImportCmd()},
		{name: "migrate", cmd: newMigrateCmd()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.cmd.Flags().Lookup(timeoutFlagName) == nil {
				t.Fatalf("%s has no --%s flag", tt.name, timeoutFlagName)
			}
			completion, ok := tt.cmd.GetFlagCompletionFunc(timeoutFlagName)
			if !ok {
				t.Fatalf("--%s has no completion function, so shells fall back to file completion", timeoutFlagName)
			}
			got, directive := completion(tt.cmd, nil, "")
			if directive != cobra.ShellCompDirectiveNoFileComp {
				t.Errorf("directive = %v, want NoFileComp", directive)
			}
			if len(got) != 0 {
				t.Errorf("completions = %v, want none", got)
			}
		})
	}
}

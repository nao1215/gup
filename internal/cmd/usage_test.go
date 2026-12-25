package cmd

import "testing"

func TestUsageLineShowsBinaryArgs(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		cmdNameUpdate: "gup update [BINARY...] [flags]",
		cmdNameCheck:  "gup check [BINARY...] [flags]",
		cmdNameRemove: "gup remove BINARY... [flags]",
	} {
		cmd, _, err := newRootCmd().Find([]string{name})
		if err != nil {
			t.Fatal(err)
		}
		if got := cmd.UseLine(); got != want {
			t.Errorf("UseLine() of %s = %q, want %q", name, got, want)
		}
	}
}

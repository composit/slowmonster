package cmd //nolint:testpackage // tests need access to unexported helpers

import "testing"

func TestNewTimesCmdFlags(t *testing.T) {
	t.Parallel()

	cmd := newTimesCmd()

	if cmd.Use != "times" {
		t.Errorf("Use = %q, want %q", cmd.Use, "times")
	}

	for _, name := range []string{"since", "until"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("missing --%s flag", name)
		}
	}
}

func TestRootCmdHasTimes(t *testing.T) {
	t.Parallel()

	for _, c := range NewRootCmd().Commands() {
		if c.Use == "times" {
			return
		}
	}

	t.Error("root command missing times subcommand")
}

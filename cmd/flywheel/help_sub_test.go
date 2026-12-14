package main

import (
	"strings"
	"testing"
)

// TestHelpPrintsSubcommandFlags checks that `flywheel help retro` lists the flags
// of each retro subcommand under its own heading, not only the bare form's flags.
func TestHelpPrintsSubcommandFlags(t *testing.T) {
	t.Parallel()
	out := helpText("retro")
	for _, want := range []string{"improve flags:", "outcome flags:", "improvements flags:"} {
		if !strings.Contains(out, want) {
			t.Errorf("helpText(retro) lacks %q:\n%s", want, out)
		}
	}
	// Each flag is defined only by its subcommand's FlagSet, so it must appear
	// after that subcommand's heading.
	for _, c := range []struct{ heading, flag string }{
		{"improve flags:", "-cause"},
		{"outcome flags:", "-measured"},
		{"improvements flags:", "-status"},
	} {
		i := strings.Index(out, c.heading)
		if i < 0 || !strings.Contains(out[i:], c.flag) {
			t.Errorf("helpText(retro) lacks %s after %q:\n%s", c.flag, c.heading, out)
		}
	}
}

// TestHelpWithoutSubcommandFlags checks that a command with no subcommand helps
// prints no subcommand heading, so its help is unchanged.
func TestHelpWithoutSubcommandFlags(t *testing.T) {
	t.Parallel()
	c, ok := commands["lint"]
	if !ok {
		t.Fatal("lint is not a registered command")
	}
	if len(c.subs) != 0 {
		t.Fatalf("lint has %d subcommand helps, want none", len(c.subs))
	}
	for _, line := range strings.Split(helpText("lint"), "\n") {
		if strings.HasSuffix(line, " flags:") {
			t.Errorf("helpText(lint) has a subcommand heading %q", line)
		}
	}
}

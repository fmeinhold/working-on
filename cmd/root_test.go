package cmd

import (
	"testing"

	"github.com/spf13/cobra"
)

// The commands that describe the binary have to run before there is a config,
// or `wo init` is unreachable and a shell asking what to complete - which is
// what homebrew does while installing - gets an error instead of a script.
func TestNeedsConfig(t *testing.T) {
	root := &cobra.Command{Use: "wo"}

	child := func(parent *cobra.Command, name string) *cobra.Command {
		cmd := &cobra.Command{Use: name}
		parent.AddCommand(cmd)
		return cmd
	}

	completion := child(root, "completion")
	fish := child(completion, "fish")

	for _, tc := range []struct {
		cmd  *cobra.Command
		want bool
	}{
		{child(root, "init"), false},
		{child(root, "version"), false},
		{child(root, "help"), false},
		{child(root, "where"), false},
		{completion, false},

		// A shell asks the subcommand, not the parent.
		{fish, false},

		// What the generated scripts actually call.
		{child(root, cobra.ShellCompRequestCmd), false},
		{child(root, cobra.ShellCompNoDescRequestCmd), false},

		// Everything that talks to toggl still needs one.
		{child(root, "start"), true},
		{child(root, "show"), true},
	} {
		if got := needsConfig(tc.cmd); got != tc.want {
			t.Errorf("needsConfig(%q) = %v, want %v", tc.cmd.Name(), got, tc.want)
		}
	}
}

// A shell asking what to complete gets completions and nothing else: the
// warning would otherwise be printed on every press of the tab key.
func TestCompletingShellIsQuiet(t *testing.T) {
	root := &cobra.Command{Use: "wo"}
	completion := &cobra.Command{Use: "completion"}
	root.AddCommand(completion)

	bash := &cobra.Command{Use: "bash"}
	completion.AddCommand(bash)

	if !completingShell(completion) {
		t.Error("the completion command should be quiet")
	}
	if !completingShell(bash) {
		t.Error("a subcommand of completion should be quiet too")
	}
	if completingShell(root) {
		t.Error("an ordinary run should not be quiet")
	}
}

func TestCountOfKeys(t *testing.T) {
	if got := countOfKeys(1); got != "1 key" {
		t.Errorf("countOfKeys(1) = %q", got)
	}
	if got := countOfKeys(4); got != "4 keys" {
		t.Errorf("countOfKeys(4) = %q", got)
	}
	if isOrAre(1) != "is" || isOrAre(2) != "are" {
		t.Error("isOrAre does not agree with its count")
	}
	if wasOrWere(1) != "was" || wasOrWere(2) != "were" {
		t.Error("wasOrWere does not agree with its count")
	}
}

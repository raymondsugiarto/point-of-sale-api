package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRootCmd_ListsSubcommands(t *testing.T) {
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"--help"})
	if err := root.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}
	for _, sub := range []string{"serve", "db", "seed"} {
		if !strings.Contains(out.String(), sub) {
			t.Fatalf("help should list %s, got:\n%s", sub, out.String())
		}
	}
}

func TestServeCmd_RejectsArgs(t *testing.T) {
	root := NewRootCmd()
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"serve", "extra"})
	if err := root.Execute(); err == nil {
		t.Fatal("expected error for unexpected arg")
	}
}

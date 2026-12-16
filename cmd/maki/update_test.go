package main

import (
	"strings"
	"testing"
)

func TestMaintenanceCommands(t *testing.T) {
	for args, command := range map[string]string{
		"--version": "--version", "update": "update",
		"update --check": "--check", "update --rollback": "--rollback",
	} {
		opt, err := parseOptions(strings.Fields(args))
		if err != nil || opt != (options{command: command}) {
			t.Fatalf("%s: %+v %v", args, opt, err)
		}
	}
	for _, args := range []string{"update --check --rollback", "update -model m", "--version update", "--rollback"} {
		if _, err := parseOptions(strings.Fields(args)); err == nil {
			t.Errorf("accepted %s", args)
		}
	}
	var out strings.Builder
	if err := runCommand("--version", &out); err != nil || !strings.HasPrefix(out.String(), "Maki dev ") {
		t.Fatal(out.String(), err)
	}
	for _, cmd := range []string{"update", "--rollback"} {
		if err := runCommand(cmd, &out); err == nil || !strings.Contains(err.Error(), "développement") {
			t.Errorf("%s: %v", cmd, err)
		}
	}
}

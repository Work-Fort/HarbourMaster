package main

import (
	"strings"
	"testing"
)

func TestInitCmdFlags(t *testing.T) {
	cmd := newInitCmd()
	if cmd.Use != "init" {
		t.Errorf("Use: got %q, want init", cmd.Use)
	}
	for _, name := range []string{"advertise-addr", "cert-dir", "cert-domain", "skip-certs", "force"} {
		if cmd.Flag(name) == nil {
			t.Errorf("missing flag --%s", name)
		}
	}
	help := cmd.Long
	if !strings.Contains(strings.ToLower(help), "swarm") {
		t.Errorf("Long help should mention swarm: %q", help)
	}
}

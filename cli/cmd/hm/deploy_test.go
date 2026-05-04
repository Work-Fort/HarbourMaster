package main

import "testing"

func TestDeployCmdFlags(t *testing.T) {
	cmd := newDeployCmd()
	for _, name := range []string{"stack-file", "stack-name", "domain", "image", "postgres-password", "timeout", "no-wait"} {
		if cmd.Flag(name) == nil {
			t.Errorf("missing flag --%s", name)
		}
	}
}

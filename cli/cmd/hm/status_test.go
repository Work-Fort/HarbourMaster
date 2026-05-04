package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestStatusCmdStub(t *testing.T) {
	cmd := newStatusCmd()
	var stderr bytes.Buffer
	cmd.SetErr(&stderr)
	err := cmd.RunE(cmd, nil)
	if err == nil {
		t.Fatal("expected non-nil error to drive non-zero exit")
	}
	var ee errExit
	if !errors.As(err, &ee) {
		t.Fatalf("expected errExit, got %T", err)
	}
	if ee.code != 64 {
		t.Errorf("exit code: got %d, want 64", ee.code)
	}
	if !strings.Contains(ee.msg, "not yet implemented (ships in M3)") {
		t.Errorf("message: got %q", ee.msg)
	}
}

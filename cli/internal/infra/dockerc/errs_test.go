package dockerc

import (
	"errors"
	"fmt"
	"testing"

	"github.com/docker/docker/errdefs"
)

func TestIsAlreadyExists(t *testing.T) {
	if !IsAlreadyExists(errdefs.Conflict(errors.New("name already in use"))) {
		t.Fatal("expected errdefs.Conflict to count as exists")
	}
	if !IsAlreadyExists(fmt.Errorf("wrapped: %w", errdefs.Conflict(errors.New("name in use")))) {
		t.Fatal("expected wrapped errdefs.Conflict to count as exists")
	}
	if IsAlreadyExists(errors.New("not a conflict")) {
		t.Fatal("plain error should not count as exists")
	}
	if IsAlreadyExists(nil) {
		t.Fatal("nil should not count as exists")
	}
}

func TestErrorMessages(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{&SocketMissingError{Path: "/var/run/docker.sock"}, "/var/run/docker.sock"},
		{&DaemonUnreachableError{Path: "/var/run/docker.sock"}, "Is the daemon running"},
		{&PermissionError{Path: "/var/run/docker.sock"}, "docker' group"},
	}
	for _, c := range cases {
		if got := c.err.Error(); !contains(got, c.want) {
			t.Errorf("err %q missing substring %q", got, c.want)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

package dockerc

import (
	"fmt"

	"github.com/docker/docker/errdefs"
)

type SocketMissingError struct{ Path string }

func (e *SocketMissingError) Error() string {
	return fmt.Sprintf("Docker socket not found at %s. Install Docker and try again.", e.Path)
}

type DaemonUnreachableError struct{ Path string }

func (e *DaemonUnreachableError) Error() string {
	return fmt.Sprintf("cannot connect to Docker at %s. Is the daemon running? Try: systemctl start docker", e.Path)
}

type PermissionError struct{ Path string }

func (e *PermissionError) Error() string {
	return fmt.Sprintf("permission denied on %s. Add your user to the 'docker' group or run as root.", e.Path)
}

func IsAlreadyExists(err error) bool {
	if err == nil {
		return false
	}
	return errdefs.IsConflict(err)
}

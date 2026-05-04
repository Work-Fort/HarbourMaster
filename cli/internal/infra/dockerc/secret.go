package dockerc

import (
	"context"

	"github.com/docker/docker/api/types/swarm"
	"github.com/docker/docker/errdefs"
)

func (c *Client) EnsureSecret(ctx context.Context, name string, data []byte) (bool, error) {
	spec := swarm.SecretSpec{
		Annotations: swarm.Annotations{Name: name},
		Data:        data,
	}
	_, err := c.SecretCreate(ctx, spec)
	if err == nil {
		return true, nil
	}
	if IsAlreadyExists(err) {
		return false, nil
	}
	return false, err
}

// SecretExists reports whether a Swarm secret with the given name is present.
// The Swarm API deliberately does not return secret values via Inspect, so the
// caller must source the value from --postgres-password or HM_POSTGRES_PASSWORD.
func (c *Client) SecretExists(ctx context.Context, name string) (bool, error) {
	_, _, err := c.SecretInspectWithRaw(ctx, name)
	if err == nil {
		return true, nil
	}
	if errdefs.IsNotFound(err) {
		return false, nil
	}
	return false, err
}

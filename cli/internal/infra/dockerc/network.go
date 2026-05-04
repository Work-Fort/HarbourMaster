package dockerc

import (
	"context"

	"github.com/docker/docker/api/types/network"
)

func (c *Client) EnsureOverlay(ctx context.Context, name string, attachable bool) (bool, error) {
	_, err := c.NetworkCreate(ctx, name, network.CreateOptions{
		Driver:     "overlay",
		Attachable: attachable,
	})
	if err == nil {
		return true, nil
	}
	if IsAlreadyExists(err) {
		return false, nil
	}
	return false, err
}

package dockerc

import (
	"context"

	"github.com/docker/docker/api/types/swarm"
)

func (c *Client) Init(ctx context.Context, advertiseAddr string) (bool, error) {
	req := swarm.InitRequest{AdvertiseAddr: advertiseAddr, ListenAddr: "0.0.0.0:2377"}
	_, err := c.SwarmInit(ctx, req)
	if err == nil {
		return true, nil
	}
	if IsAlreadyExists(err) {
		return false, nil
	}
	return false, err
}

func (c *Client) IsManager(ctx context.Context) (bool, error) {
	info, err := c.Info(ctx)
	if err != nil {
		return false, err
	}
	return info.Swarm.ControlAvailable, nil
}

func (c *Client) LocalState(ctx context.Context) (string, bool, error) {
	info, err := c.Info(ctx)
	if err != nil {
		return "", false, err
	}
	return string(info.Swarm.LocalNodeState), info.Swarm.ControlAvailable, nil
}

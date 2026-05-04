package dockerc

import (
	"context"
	"errors"
	"net"
	"os"

	"github.com/docker/docker/client"
)

type Client struct{ *client.Client }

func New(ctx context.Context, socket string) (*Client, error) {
	if _, err := os.Stat(socket); err != nil {
		if os.IsNotExist(err) {
			return nil, &SocketMissingError{Path: socket}
		}
		if os.IsPermission(err) {
			return nil, &PermissionError{Path: socket}
		}
		return nil, err
	}

	c, err := client.NewClientWithOpts(
		client.WithHost("unix://"+socket),
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		return nil, err
	}

	if _, err := c.Ping(ctx); err != nil {
		var nerr *net.OpError
		if errors.As(err, &nerr) {
			return nil, &DaemonUnreachableError{Path: socket}
		}
		if os.IsPermission(err) {
			return nil, &PermissionError{Path: socket}
		}
		return nil, err
	}
	return &Client{Client: c}, nil
}

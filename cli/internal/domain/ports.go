package domain

import "context"

type SwarmManager interface {
	Init(ctx context.Context, advertiseAddr string) (created bool, err error)
	IsManager(ctx context.Context) (bool, error)
	// LocalState returns the node's local Swarm state (e.g. "inactive", "active",
	// "pending", "error") and whether it is a manager. Used by `hm init` to detect
	// worker-node mis-targeting before attempting SwarmInit.
	LocalState(ctx context.Context) (state string, isManager bool, err error)
}

type NetworkManager interface {
	EnsureOverlay(ctx context.Context, name string, attachable bool) (created bool, err error)
}

type SecretManager interface {
	EnsureSecret(ctx context.Context, name string, data []byte) (created bool, err error)
	ReadSecret(ctx context.Context, name string) ([]byte, error)
}

type CertGenerator interface {
	EnsureCert(dir, commonName string, force bool) (created bool, err error)
}

type SecretGenerator interface {
	HexBytes(n int) ([]byte, error)
}

type StackDeployer interface {
	Deploy(ctx context.Context, stackName, stackFilePath string, env map[string]string) error
	WaitForHealth(ctx context.Context, stackName string) ([]ServiceStatus, error)
}

package domain

import "errors"

var (
	ErrDockerUnavailable = errors.New("docker daemon unavailable")
	ErrDockerPermission  = errors.New("permission denied on docker socket")
	ErrSwarmNotManager   = errors.New("node is not a swarm manager")
	ErrStackFileMissing  = errors.New("stack file not found")
	ErrStackFileInvalid  = errors.New("stack file invalid")
	ErrDeployTimeout     = errors.New("deploy timed out waiting for healthy services")
	ErrServiceUnhealthy  = errors.New("one or more services failed to become healthy")
	ErrCertExists        = errors.New("certificate already exists; pass --force to overwrite")
	ErrImagePull         = errors.New("image pull failed")
)

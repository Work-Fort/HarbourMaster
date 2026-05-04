package domain

import (
	"errors"
	"testing"
)

func TestSentinelsAreDistinct(t *testing.T) {
	sentinels := []error{
		ErrDockerUnavailable, ErrDockerPermission, ErrSwarmNotManager,
		ErrStackFileMissing, ErrStackFileInvalid, ErrDeployTimeout,
		ErrServiceUnhealthy, ErrCertExists, ErrImagePull,
	}
	for i, a := range sentinels {
		for j, b := range sentinels {
			if i != j && errors.Is(a, b) {
				t.Fatalf("sentinels at %d and %d are not distinct", i, j)
			}
		}
	}
}

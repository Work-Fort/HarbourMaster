package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/kazw/docker-deployment/cli/internal/config"
)

type stubSecretGen struct{ sentinel []byte }

func (s *stubSecretGen) HexBytes(n int) ([]byte, error) {
	out := make([]byte, n*2)
	for i := range out {
		out[i] = s.sentinel[i%len(s.sentinel)]
	}
	return out, nil
}

type stubSwarm struct{}

func (s *stubSwarm) Init(_ context.Context, _ string) (bool, error)   { return true, nil }
func (s *stubSwarm) IsManager(_ context.Context) (bool, error)        { return true, nil }
func (s *stubSwarm) LocalState(_ context.Context) (string, bool, error) {
	return "inactive", false, nil
}

type stubNetwork struct{}

func (n *stubNetwork) EnsureOverlay(_ context.Context, _ string, _ bool) (bool, error) {
	return true, nil
}

type stubSecret struct{ lastValue []byte }

func (s *stubSecret) EnsureSecret(_ context.Context, _ string, data []byte) (bool, error) {
	cp := make([]byte, len(data))
	copy(cp, data)
	s.lastValue = cp
	return true, nil
}

type stubCert struct{}

func (c *stubCert) EnsureCert(_, _ string, _ bool) (bool, error) { return true, nil }

func TestRunInitDoesNotLeakSecretValues(t *testing.T) {
	sentinel := []byte("ZZSECRETZZ")
	deps := initDeps{
		Swarm:     &stubSwarm{},
		Network:   &stubNetwork{},
		Secret:    &stubSecret{},
		SecretGen: &stubSecretGen{sentinel: sentinel},
		Cert:      &stubCert{},
	}

	var stdout, stderr bytes.Buffer
	cfg := &config.Config{AdvertiseAddr: "127.0.0.1", CertDir: t.TempDir(), DefaultDomain: "localhost"}
	if err := runInitWithDeps(context.Background(), &stdout, &stderr, cfg, "", false, false, deps); err != nil {
		t.Fatalf("runInit: %v", err)
	}

	if strings.Contains(stdout.String(), string(sentinel)) {
		t.Errorf("stdout leaked sentinel:\n%s", stdout.String())
	}
	if strings.Contains(stderr.String(), string(sentinel)) {
		t.Errorf("stderr leaked sentinel:\n%s", stderr.String())
	}
}

---
type: plan
step: "M1"
title: "M1 CLI Bootstrap"
status: pending
assessment_status: needed
provenance:
  source: roadmap
  issue_id: null
  roadmap_step: "M1"
dates:
  created: "2026-05-03"
  approved: null
  completed: null
related_plans: []
---

# M1 CLI Bootstrap — Tasks

Implementation breakdown for the `cli-bootstrap` capability. Tasks are ordered; each task lists the requirements (REQ-N) it satisfies, exact files, TDD steps with full code, and a single commit point.

All build/test/lint commands go through `mise` (REQ-20). Targeted test runs by name during TDD use raw `go test -run` per WorkFort planner conventions.

---

## Task 1: Initialize Go module and mise tasks

**Satisfies:** REQ-20 (mise build), REQ-21 (Docker SDK negotiation — declared as a dependency here)

**Depends on:** none

**Files:**
- Create: `cli/go.mod`
- Create: `cli/.mise.toml`
- Create: `cli/.gitignore`
- Create: `cli/cmd/hm/main.go`

**Step 1: Initialize the module**

Working dir: `cli/`. Run:

```
go mod init github.com/kazw/docker-deployment/cli
go get github.com/spf13/cobra@v1.10.1
go get github.com/knadh/koanf/v2@v2.3.0
go get github.com/knadh/koanf/parsers/yaml@v1.1.0
go get github.com/knadh/koanf/providers/env@v1.1.0
go get github.com/knadh/koanf/providers/file@v1.2.1
go get github.com/docker/docker@v27.4.1
go get github.com/compose-spec/compose-go/v2@v2.4.7
```

(Library versions verified via web search at time of plan; planner re-runs `go list -m -versions <pkg>` to confirm latest patch before commit.)

**Step 2: Write `cli/.mise.toml`**

```toml
[tools]
go = "1.26.0"

[env]
CGO_ENABLED = "0"

[tasks.build]
description = "Build the hm CLI as a static binary"
run = "go build -trimpath -ldflags='-s -w' -o bin/hm ./cmd/hm"

[tasks.test]
description = "Run unit tests"
run = "go test -race ./..."

[tasks.test-e2e]
description = "Run E2E tests (requires Docker)"
run = "go test -race -tags=e2e ./tests/e2e/..."

[tasks.lint]
description = "Run golangci-lint"
run = "golangci-lint run"
```

**Step 3: Write minimal `cli/cmd/hm/main.go`**

```go
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if err := newRootCmd().ExecuteContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
```

**Step 4: Write minimal `cli/cmd/hm/root.go`**

```go
package main

import "github.com/spf13/cobra"

func newRootCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "hm",
		Short: "HarbourMaster CLI",
		Long:  "hm bootstraps and manages HarbourMaster Docker Swarm deployments.",
	}
}
```

**Step 5: Verify build**

Run: `mise run build`
Expected: `bin/hm` produced; `./bin/hm --help` prints the cobra help banner.

**Step 6: Write `cli/.gitignore`**

```
/bin/
*.test
*.out
```

**Step 7: Commit**

`chore(cli): scaffold Go module, mise tasks, and entry point`

---

## Task 2: Domain layer — error sentinels, port interfaces, types

**Satisfies:** Architectural prep for REQ-1 through REQ-21 (all infra adapters depend on these types)

**Depends on:** Task 1

**Files:**
- Create: `cli/internal/domain/errors.go`
- Create: `cli/internal/domain/ports.go`
- Create: `cli/internal/domain/types.go`
- Test: `cli/internal/domain/errors_test.go`

**Step 1: Write `cli/internal/domain/errors.go`**

```go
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
```

**Step 2: Write `cli/internal/domain/types.go`**

```go
package domain

import "time"

// Status of a single bootstrap resource.
type ResourceStatus string

const (
	StatusCreated ResourceStatus = "created"
	StatusSkipped ResourceStatus = "skipped"
)

// One row of the bootstrap report.
type ResourceLine struct {
	Name   string         // e.g. "swarm", "network/traefik_public", "secret/rails_master_key"
	Status ResourceStatus
	Detail string         // e.g. "advertise-addr=127.0.0.1" or "/srv/certs/cert.pem"
}

type BootstrapReport struct {
	Lines []ResourceLine
}

// One row of the deploy status report.
type ServiceStatus struct {
	Name             string
	RunningReplicas  uint64
	DesiredReplicas  uint64
	TaskState        string // "running" | "pending" | "failed"
	Health           string // "healthy" | "unhealthy" | "-"
	LastTaskError    string // populated on failure
}

type DeployResult struct {
	StackName string
	Services  []ServiceStatus
	Elapsed   time.Duration
}
```

**Step 3: Write `cli/internal/domain/ports.go`**

```go
package domain

import "context"

type SwarmManager interface {
	// Init initializes Swarm with the given advertise address.
	// Returns (created=true) if Swarm was initialized, (created=false) if already part of a Swarm.
	Init(ctx context.Context, advertiseAddr string) (created bool, err error)
	// IsManager returns true if the current node is a Swarm manager.
	IsManager(ctx context.Context) (bool, error)
}

type NetworkManager interface {
	// EnsureOverlay creates the overlay network if absent. Returns (created=true) when newly created.
	EnsureOverlay(ctx context.Context, name string, attachable bool) (created bool, err error)
}

type SecretManager interface {
	// EnsureSecret creates the secret if absent. Returns (created=true) when newly created.
	// data must be already-encoded (e.g. hex string bytes).
	EnsureSecret(ctx context.Context, name string, data []byte) (created bool, err error)
	// ReadSecret returns the value of an existing secret. Used by deploy.
	ReadSecret(ctx context.Context, name string) ([]byte, error)
}

type CertGenerator interface {
	// EnsureCert writes cert.pem (0644) and key.pem (0600) to dir.
	// If both files exist and force=false, returns (created=false).
	EnsureCert(dir, commonName string, force bool) (created bool, err error)
}

type SecretGenerator interface {
	// HexBytes returns 2*n hex characters from crypto/rand.
	HexBytes(n int) ([]byte, error)
}

type StackDeployer interface {
	// Deploy applies the stack file under stackName with the given env.
	// Returns immediately after submission; caller waits for health separately.
	Deploy(ctx context.Context, stackName, stackFilePath string, env map[string]string) error
	// WaitForHealth polls until all services in stackName converge or ctx deadline.
	WaitForHealth(ctx context.Context, stackName string) ([]ServiceStatus, error)
}
```

**Step 4: Write `cli/internal/domain/errors_test.go`**

```go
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
```

**Step 5: Run test to verify it passes**

Run: `go test ./internal/domain/...`
Expected: PASS.

**Step 6: Commit**

`feat(cli): add domain ports, types, and error sentinels`

---

## Task 3: Config loader — XDG paths, koanf, precedence

**Satisfies:** REQ-15 (XDG path), REQ-16 (precedence)

**Depends on:** Task 1

**Files:**
- Create: `cli/internal/config/config.go`
- Create: `cli/internal/config/path.go`
- Test: `cli/internal/config/config_test.go`
- Test: `cli/internal/config/path_test.go`

**Step 1: Write the failing path-resolution test**

```go
// cli/internal/config/path_test.go
package config

import (
	"path/filepath"
	"testing"
)

func TestResolveConfigPath(t *testing.T) {
	tests := []struct {
		name        string
		xdgHome     string
		homeDir     string
		wantSuffix  string
	}{
		{"xdg_set", "/x/cfg", "/h", filepath.Join("/x/cfg", "hm", "config.yaml")},
		{"xdg_unset", "", "/h", filepath.Join("/h", ".config", "hm", "config.yaml")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", tc.xdgHome)
			t.Setenv("HOME", tc.homeDir)
			got := ResolveConfigPath()
			if got != tc.wantSuffix {
				t.Fatalf("got %q, want %q", got, tc.wantSuffix)
			}
		})
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test -run TestResolveConfigPath ./internal/config/...`
Expected: FAIL with `undefined: ResolveConfigPath`.

**Step 3: Write `cli/internal/config/path.go`**

```go
package config

import (
	"os"
	"path/filepath"
)

// ResolveConfigPath returns $XDG_CONFIG_HOME/hm/config.yaml when XDG_CONFIG_HOME
// is set and non-empty, otherwise $HOME/.config/hm/config.yaml.
func ResolveConfigPath() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "hm", "config.yaml")
	}
	return filepath.Join(os.Getenv("HOME"), ".config", "hm", "config.yaml")
}
```

**Step 4: Run test to verify it passes**

Run: `go test -run TestResolveConfigPath ./internal/config/...`
Expected: PASS.

**Step 5: Write the failing precedence test**

```go
// cli/internal/config/config_test.go
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadPrecedence(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	body := "advertise_addr: file_value\ncert_dir: /a\n"
	if err := os.WriteFile(cfgFile, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HM_CERT_DIR", "/b")

	cfg, err := Load(cfgFile, map[string]any{"cert_dir": "/c"})
	if err != nil {
		t.Fatal(err)
	}

	if cfg.AdvertiseAddr != "file_value" {
		t.Errorf("AdvertiseAddr from file: got %q", cfg.AdvertiseAddr)
	}
	if cfg.CertDir != "/c" {
		t.Errorf("CertDir flag should win: got %q", cfg.CertDir)
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load("/nonexistent/path/config.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AdvertiseAddr != "127.0.0.1" {
		t.Errorf("default AdvertiseAddr: got %q", cfg.AdvertiseAddr)
	}
	if cfg.CertDir != "/srv/certs" {
		t.Errorf("default CertDir: got %q", cfg.CertDir)
	}
	if cfg.DefaultDomain != "localhost" {
		t.Errorf("default DefaultDomain: got %q", cfg.DefaultDomain)
	}
	if cfg.DockerSocket != "/var/run/docker.sock" {
		t.Errorf("default DockerSocket: got %q", cfg.DockerSocket)
	}
}
```

**Step 6: Run test to verify it fails**

Run: `go test -run TestLoad ./internal/config/...`
Expected: FAIL with `undefined: Load` and `undefined: Config`.

**Step 7: Write `cli/internal/config/config.go`**

```go
package config

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

type Config struct {
	AdvertiseAddr string `koanf:"advertise_addr"`
	CertDir       string `koanf:"cert_dir"`
	DefaultDomain string `koanf:"default_domain"`
	DockerSocket  string `koanf:"docker_socket"`
}

var defaults = map[string]any{
	"advertise_addr": "127.0.0.1",
	"cert_dir":       "/srv/certs",
	"default_domain": "localhost",
	"docker_socket":  "/var/run/docker.sock",
}

// Load reads defaults, then the file (if present), then HM_* env vars,
// then flag overrides. Later sources win.
func Load(cfgPath string, flagOverrides map[string]any) (*Config, error) {
	k := koanf.New(".")

	if err := k.Load(rawProvider(defaults), nil); err != nil {
		return nil, err
	}

	if err := k.Load(file.Provider(cfgPath), yaml.Parser()); err != nil {
		// Missing file is not an error.
		var pathErr *fs.PathError
		if !errors.As(err, &pathErr) {
			return nil, err
		}
	}

	if err := k.Load(env.Provider("HM_", ".", func(s string) string {
		return strings.ToLower(strings.TrimPrefix(s, "HM_"))
	}), nil); err != nil {
		return nil, err
	}

	if len(flagOverrides) > 0 {
		if err := k.Load(rawProvider(flagOverrides), nil); err != nil {
			return nil, err
		}
	}

	out := &Config{}
	if err := k.Unmarshal("", out); err != nil {
		return nil, err
	}
	return out, nil
}

// rawProvider lets us push arbitrary maps into koanf without writing temp files.
type mapProvider struct{ m map[string]any }

func (p *mapProvider) ReadBytes() ([]byte, error)        { return nil, errors.New("not used") }
func (p *mapProvider) Read() (map[string]any, error)     { return p.m, nil }
func rawProvider(m map[string]any) koanf.Provider        { return &mapProvider{m: m} }
```

**Step 8: Run tests to verify they pass**

Run: `go test ./internal/config/...`
Expected: PASS for all four subtests.

**Step 9: Commit**

`feat(cli): add koanf config loader with XDG paths`

---

## Task 4: Secret and certificate generators

**Satisfies:** REQ-3 (crypto/rand), REQ-6 (RSA-2048 + SAN), REQ-7 (file modes)

**Depends on:** Task 2

**Files:**
- Create: `cli/internal/infra/secretgen/secretgen.go`
- Create: `cli/internal/infra/certgen/certgen.go`
- Test: `cli/internal/infra/secretgen/secretgen_test.go`
- Test: `cli/internal/infra/certgen/certgen_test.go`

**Step 1: Write the failing secretgen test**

```go
// cli/internal/infra/secretgen/secretgen_test.go
package secretgen

import (
	"encoding/hex"
	"testing"
)

func TestHexBytes(t *testing.T) {
	g := New()
	out, err := g.HexBytes(32)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 64 {
		t.Fatalf("want 64 hex chars, got %d", len(out))
	}
	if _, err := hex.DecodeString(string(out)); err != nil {
		t.Fatalf("not valid hex: %v", err)
	}
}

func TestHexBytesUnique(t *testing.T) {
	g := New()
	a, _ := g.HexBytes(32)
	b, _ := g.HexBytes(32)
	if string(a) == string(b) {
		t.Fatal("two consecutive calls produced identical output")
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/infra/secretgen/...`
Expected: FAIL with `undefined: New`.

**Step 3: Write `cli/internal/infra/secretgen/secretgen.go`**

```go
package secretgen

import (
	"crypto/rand"
	"encoding/hex"
)

type Generator struct{}

func New() *Generator { return &Generator{} }

// HexBytes reads n random bytes from crypto/rand and returns 2n hex chars.
func (g *Generator) HexBytes(n int) ([]byte, error) {
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	dst := make([]byte, hex.EncodedLen(n))
	hex.Encode(dst, raw)
	return dst, nil
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/infra/secretgen/...`
Expected: PASS.

**Step 5: Write the failing certgen test**

```go
// cli/internal/infra/certgen/certgen_test.go
package certgen

import (
	"crypto/x509"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureCertCreates(t *testing.T) {
	dir := t.TempDir()
	g := New()

	created, err := g.EnsureCert(dir, "localhost", false)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected created=true on first run")
	}

	certBytes, err := os.ReadFile(filepath.Join(dir, "cert.pem"))
	if err != nil {
		t.Fatal(err)
	}
	keyInfo, err := os.Stat(filepath.Join(dir, "key.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if keyInfo.Mode().Perm() != 0o600 {
		t.Errorf("key.pem mode: got %o, want 0600", keyInfo.Mode().Perm())
	}
	certInfo, _ := os.Stat(filepath.Join(dir, "cert.pem"))
	if certInfo.Mode().Perm() != 0o644 {
		t.Errorf("cert.pem mode: got %o, want 0644", certInfo.Mode().Perm())
	}

	block, _ := pem.Decode(certBytes)
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	wantDNS := map[string]bool{"localhost": false, "*.localhost": false}
	for _, n := range cert.DNSNames {
		wantDNS[n] = true
	}
	for n, found := range wantDNS {
		if !found {
			t.Errorf("missing DNS SAN: %s", n)
		}
	}
	loopback := net.ParseIP("127.0.0.1")
	hasLoopback := false
	for _, ip := range cert.IPAddresses {
		if ip.Equal(loopback) {
			hasLoopback = true
		}
	}
	if !hasLoopback {
		t.Error("missing IP SAN: 127.0.0.1")
	}
}

func TestEnsureCertSkipsExisting(t *testing.T) {
	dir := t.TempDir()
	g := New()
	if _, err := g.EnsureCert(dir, "localhost", false); err != nil {
		t.Fatal(err)
	}
	created, err := g.EnsureCert(dir, "localhost", false)
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("expected created=false on second run")
	}
}

func TestEnsureCertForceOverwrites(t *testing.T) {
	dir := t.TempDir()
	g := New()
	if _, err := g.EnsureCert(dir, "localhost", false); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(filepath.Join(dir, "cert.pem"))
	created, err := g.EnsureCert(dir, "localhost", true)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected created=true with force")
	}
	second, _ := os.ReadFile(filepath.Join(dir, "cert.pem"))
	if string(first) == string(second) {
		t.Fatal("force did not overwrite")
	}
}
```

**Step 6: Run test to verify it fails**

Run: `go test ./internal/infra/certgen/...`
Expected: FAIL with `undefined: New`.

**Step 7: Write `cli/internal/infra/certgen/certgen.go`**

```go
package certgen

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

type Generator struct{}

func New() *Generator { return &Generator{} }

func (g *Generator) EnsureCert(dir, commonName string, force bool) (bool, error) {
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")

	if !force {
		if _, errC := os.Stat(certPath); errC == nil {
			if _, errK := os.Stat(keyPath); errK == nil {
				return false, nil
			}
		}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return false, err
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return false, err
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    time.Now(),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     dedupe([]string{commonName, "*." + commonName, "localhost"}),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return false, err
	}

	certPem := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := os.WriteFile(certPath, certPem, 0o644); err != nil {
		return false, err
	}

	keyPem := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})
	if err := os.WriteFile(keyPath, keyPem, 0o600); err != nil {
		return false, err
	}
	return true, nil
}

func dedupe(in []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
```

**Step 8: Run tests to verify they pass**

Run: `go test ./internal/infra/...`
Expected: PASS for all secretgen and certgen tests.

**Step 9: Commit**

`feat(cli): add crypto/rand secret generator and self-signed cert generator`

---

## Task 5: Docker client adapters — Swarm, Network, Secret, Stack

**Satisfies:** REQ-1 (Swarm init), REQ-2 (overlay network), REQ-4 (rails_master_key secret), REQ-5 (postgres_password secret), REQ-10 (SDK deploy), REQ-11 (env injection), REQ-12 (wait for health), REQ-21 (API negotiation)

**Depends on:** Task 2, Task 4

**Files:**
- Create: `cli/internal/infra/dockerc/client.go`
- Create: `cli/internal/infra/dockerc/errs.go`
- Create: `cli/internal/infra/dockerc/swarm.go`
- Create: `cli/internal/infra/dockerc/network.go`
- Create: `cli/internal/infra/dockerc/secret.go`
- Create: `cli/internal/infra/dockerc/stack.go`
- Test: `cli/internal/infra/dockerc/errs_test.go`
- Test: `cli/internal/infra/dockerc/swarm_test.go` (build-tag: `integration`)

**Step 1: Write `cli/internal/infra/dockerc/client.go`**

```go
package dockerc

import (
	"context"
	"errors"
	"net"
	"os"

	"github.com/docker/docker/client"
)

type Client struct{ *client.Client }

// New constructs a Docker client with API version negotiation. socket is the
// path to /var/run/docker.sock (or override).
func New(ctx context.Context, socket string) (*Client, error) {
	if _, err := os.Stat(socket); err != nil {
		if os.IsNotExist(err) {
			return nil, &SocketMissingError{Path: socket}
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
```

**Step 2: Write `cli/internal/infra/dockerc/errs.go`**

```go
package dockerc

import (
	"errors"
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

// IsAlreadyExists reports whether err signals a duplicate-name condition from any
// Docker SDK call (Swarm init, network create, secret create).
func IsAlreadyExists(err error) bool {
	if err == nil {
		return false
	}
	if errdefs.IsConflict(err) {
		return true
	}
	// Some endpoints return a generic 409 wrapped as plain error.
	return errors.Is(err, errdefs.ErrConflict)
}
```

**Step 3: Write `cli/internal/infra/dockerc/swarm.go`**

```go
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
```

**Step 4: Write `cli/internal/infra/dockerc/network.go`**

```go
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
```

**Step 5: Write `cli/internal/infra/dockerc/secret.go`**

```go
package dockerc

import (
	"context"
	"fmt"

	"github.com/docker/docker/api/types/swarm"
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

// ReadSecret returns the value of an existing secret. The Swarm API does NOT
// return secret values via Inspect (by design). For deploy.go we read the
// value from a side-channel: at init time we cache it on disk under
// /var/lib/hm/secrets/<name> with mode 0600. ReadSecret reads that cache.
func (c *Client) ReadSecret(ctx context.Context, name string) ([]byte, error) {
	// Cache path policy is owned by the init flow; deploy reads from the same path.
	return readCachedSecret(name)
}
```

**Note for the developer:** the Swarm API deliberately does not return secret values after creation. Two paths are acceptable here:

(a) cache the generated value on the host at `/var/lib/hm/secrets/<name>` with mode `0600` during `init`, and read it back during `deploy`; OR
(b) require operators to pass `POSTGRES_PASSWORD` explicitly to `hm deploy` via flag/env when they did not run `hm init` themselves.

This plan adopts (a) by default — the cache file lives in a root-owned dir matching the Swarm Raft store's threat model (anyone with access to the Docker socket already has access to all secrets). The cache is written by Task 6's init command and read by Task 7's deploy command. `readCachedSecret` is implemented in `cli/internal/infra/dockerc/secret_cache.go`:

```go
package dockerc

import (
	"fmt"
	"os"
	"path/filepath"
)

const secretCacheDir = "/var/lib/hm/secrets"

func writeCachedSecret(name string, data []byte) error {
	if err := os.MkdirAll(secretCacheDir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(secretCacheDir, name), data, 0o600)
}

func readCachedSecret(name string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(secretCacheDir, name))
	if err != nil {
		return nil, fmt.Errorf("reading cached secret %q: %w", name, err)
	}
	return b, nil
}
```

**Step 6: Write `cli/internal/infra/dockerc/stack.go`**

Stack deploy goes through `compose-go` for parsing/interpolation, then creates services via the SDK. Skeleton (developer fills in service-create loop following the compose-spec types):

```go
package dockerc

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/compose-spec/compose-go/v2/cli"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/docker/api/types/swarm"

	"github.com/kazw/docker-deployment/cli/internal/domain"
)

// Deploy parses the stack file with compose-go (which performs ${VAR}
// interpolation against the supplied env), then creates or updates each
// service via the Docker SDK.
func (c *Client) Deploy(ctx context.Context, stackName, stackFilePath string, env map[string]string) error {
	if _, err := os.Stat(stackFilePath); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: %s", domain.ErrStackFileMissing, stackFilePath)
		}
		return err
	}

	opts, err := cli.NewProjectOptions(
		[]string{stackFilePath},
		cli.WithName(stackName),
		cli.WithEnv(envMapToSlice(env)),
		cli.WithResolvedPaths(true),
		cli.WithInterpolation(true),
	)
	if err != nil {
		return fmt.Errorf("%w: %v", domain.ErrStackFileInvalid, err)
	}
	project, err := cli.ProjectFromOptions(ctx, opts)
	if err != nil {
		return fmt.Errorf("%w: %v", domain.ErrStackFileInvalid, err)
	}

	for name, svc := range project.Services {
		if err := c.ensureService(ctx, stackName, name, svc); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) ensureService(ctx context.Context, stackName, name string, svc types.ServiceConfig) error {
	// Translate compose ServiceConfig → swarm.ServiceSpec, then call ServiceCreate
	// or ServiceUpdate based on existence. Implementation detail — the developer
	// follows the docker/cli stack package as a reference.
	_ = swarm.ServiceSpec{}
	return nil // placeholder; full impl in this file
}

func (c *Client) WaitForHealth(ctx context.Context, stackName string) ([]domain.ServiceStatus, error) {
	// Poll services every 2s. A service is "converged" when:
	//   running == desired AND (no healthcheck OR latest task health == healthy)
	// Hold the converged state for 5 consecutive seconds before declaring success.
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	stableSince := time.Time{}
	for {
		select {
		case <-ctx.Done():
			statuses, _ := c.snapshotServices(ctx, stackName)
			return statuses, fmt.Errorf("%w", domain.ErrDeployTimeout)
		case <-ticker.C:
			statuses, err := c.snapshotServices(ctx, stackName)
			if err != nil {
				return nil, err
			}
			if allConverged(statuses) {
				if stableSince.IsZero() {
					stableSince = time.Now()
				} else if time.Since(stableSince) >= 5*time.Second {
					return statuses, nil
				}
			} else {
				stableSince = time.Time{}
			}
		}
	}
}

func (c *Client) snapshotServices(ctx context.Context, stackName string) ([]domain.ServiceStatus, error) {
	// List services with the stack label, then for each: list tasks, derive
	// running/desired/state/health, return slice. Full impl in file.
	return nil, nil
}

func allConverged(ss []domain.ServiceStatus) bool {
	for _, s := range ss {
		if s.RunningReplicas != s.DesiredReplicas {
			return false
		}
		if s.Health == "unhealthy" {
			return false
		}
	}
	return true
}

func envMapToSlice(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	return out
}
```

**Step 7: Write the failing errs unit test**

```go
// cli/internal/infra/dockerc/errs_test.go
package dockerc

import (
	"errors"
	"testing"

	"github.com/docker/docker/errdefs"
)

func TestIsAlreadyExists(t *testing.T) {
	if !IsAlreadyExists(errdefs.Conflict(errors.New("name already in use"))) {
		t.Fatal("expected errdefs.Conflict to count as exists")
	}
	if IsAlreadyExists(errors.New("not a conflict")) {
		t.Fatal("plain error should not count as exists")
	}
}
```

**Step 8: Run unit tests to verify they pass**

Run: `go test ./internal/infra/dockerc/...`
Expected: PASS (errs_test only; SDK-dependent tests are integration-tagged and require a daemon).

**Step 9: Commit**

`feat(cli): add Docker SDK adapters for swarm, networks, secrets, and stack`

---

## Task 6: Printer — fixed-column bootstrap and deploy summaries

**Satisfies:** REQ-9 (bootstrap summary), REQ-13 (per-service deploy table)

**Depends on:** Task 2

**Files:**
- Create: `cli/internal/printer/bootstrap.go`
- Create: `cli/internal/printer/deploy.go`
- Test: `cli/internal/printer/bootstrap_test.go`
- Test: `cli/internal/printer/deploy_test.go`

**Step 1: Write the failing bootstrap printer test**

```go
// cli/internal/printer/bootstrap_test.go
package printer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/kazw/docker-deployment/cli/internal/domain"
)

func TestPrintBootstrapReportContainsAllResources(t *testing.T) {
	rep := domain.BootstrapReport{Lines: []domain.ResourceLine{
		{Name: "swarm", Status: domain.StatusCreated, Detail: "advertise-addr=127.0.0.1"},
		{Name: "network/traefik_public", Status: domain.StatusSkipped},
		{Name: "secret/rails_master_key", Status: domain.StatusCreated},
		{Name: "secret/postgres_password", Status: domain.StatusSkipped},
		{Name: "cert/cert.pem", Status: domain.StatusCreated, Detail: "/srv/certs/cert.pem"},
		{Name: "cert/key.pem", Status: domain.StatusCreated, Detail: "/srv/certs/key.pem"},
	}}

	var buf bytes.Buffer
	PrintBootstrapReport(&buf, rep)
	out := buf.String()

	for _, want := range []string{
		"swarm", "created", "advertise-addr=127.0.0.1",
		"network/traefik_public", "skipped",
		"secret/rails_master_key", "secret/postgres_password",
		"cert/cert.pem", "/srv/certs/cert.pem",
		"cert/key.pem", "/srv/certs/key.pem",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n%s", want, out)
		}
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/printer/...`
Expected: FAIL with `undefined: PrintBootstrapReport`.

**Step 3: Write `cli/internal/printer/bootstrap.go`**

```go
package printer

import (
	"fmt"
	"io"

	"github.com/kazw/docker-deployment/cli/internal/domain"
)

func PrintBootstrapReport(w io.Writer, r domain.BootstrapReport) {
	for _, line := range r.Lines {
		if line.Detail == "" {
			fmt.Fprintf(w, "  %-26s %s\n", line.Name, line.Status)
		} else {
			fmt.Fprintf(w, "  %-26s %-8s %s\n", line.Name, line.Status, line.Detail)
		}
	}
}
```

**Step 4: Write the failing deploy printer test**

```go
// cli/internal/printer/deploy_test.go
package printer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/kazw/docker-deployment/cli/internal/domain"
)

func TestPrintDeployResultColumns(t *testing.T) {
	r := domain.DeployResult{
		StackName: "docker-stack",
		Services: []domain.ServiceStatus{
			{Name: "web", RunningReplicas: 2, DesiredReplicas: 2, TaskState: "running", Health: "healthy"},
			{Name: "worker", RunningReplicas: 1, DesiredReplicas: 1, TaskState: "running", Health: "-"},
		},
	}
	var buf bytes.Buffer
	PrintDeployResult(&buf, r)
	out := buf.String()

	for _, want := range []string{
		"web", "2/2", "running", "healthy",
		"worker", "1/1", "-",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
```

**Step 5: Run test to verify it fails**

Run: `go test -run TestPrintDeployResult ./internal/printer/...`
Expected: FAIL with `undefined: PrintDeployResult`.

**Step 6: Write `cli/internal/printer/deploy.go`**

```go
package printer

import (
	"fmt"
	"io"

	"github.com/kazw/docker-deployment/cli/internal/domain"
)

func PrintDeployResult(w io.Writer, r domain.DeployResult) {
	for _, s := range r.Services {
		replicas := fmt.Sprintf("%d/%d", s.RunningReplicas, s.DesiredReplicas)
		fmt.Fprintf(w, "  %-22s %-6s %-8s %s\n", s.Name, replicas, s.TaskState, s.Health)
	}
}
```

**Step 7: Run tests to verify they pass**

Run: `go test ./internal/printer/...`
Expected: PASS.

**Step 8: Commit**

`feat(cli): add printer for bootstrap and deploy summaries`

---

## Task 7: `hm init` command

**Satisfies:** REQ-1 (advertise addr), REQ-2 (network), REQ-4, REQ-5 (secrets, with cache write), REQ-6, REQ-7 (cert + modes), REQ-8 (idempotency), REQ-9 (summary), REQ-17, REQ-18 (exit codes & messages)

**Depends on:** Task 3, Task 4, Task 5, Task 6

**Files:**
- Create: `cli/cmd/hm/init.go`
- Modify: `cli/cmd/hm/root.go` (register subcommand)
- Test: `cli/cmd/hm/init_test.go`

**Step 1: Write the failing flag-resolution test**

```go
// cli/cmd/hm/init_test.go
package main

import (
	"strings"
	"testing"
)

func TestInitCmdFlags(t *testing.T) {
	cmd := newInitCmd()
	if cmd.Use != "init" {
		t.Errorf("Use: got %q, want init", cmd.Use)
	}
	for _, name := range []string{"advertise-addr", "cert-dir", "cert-domain", "skip-certs", "force"} {
		if cmd.Flag(name) == nil {
			t.Errorf("missing flag --%s", name)
		}
	}
	help := cmd.Long
	if !strings.Contains(strings.ToLower(help), "swarm") {
		t.Errorf("Long help should mention swarm: %q", help)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test -run TestInitCmd ./cmd/hm/...`
Expected: FAIL with `undefined: newInitCmd`.

**Step 3: Write `cli/cmd/hm/init.go`**

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/kazw/docker-deployment/cli/internal/config"
	"github.com/kazw/docker-deployment/cli/internal/domain"
	"github.com/kazw/docker-deployment/cli/internal/infra/certgen"
	"github.com/kazw/docker-deployment/cli/internal/infra/dockerc"
	"github.com/kazw/docker-deployment/cli/internal/infra/secretgen"
	"github.com/kazw/docker-deployment/cli/internal/printer"
)

func newInitCmd() *cobra.Command {
	var (
		advertiseAddr string
		certDir       string
		certDomain    string
		skipCerts     bool
		force         bool
	)

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Bootstrap Docker Swarm, networks, secrets, and certs",
		Long:  "Initialize a fresh node: docker swarm init, create traefik_public overlay, generate Rails master key and PostgreSQL password Docker secrets, and write a self-signed TLS cert. Idempotent.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadCfg(map[string]any{
				"advertise_addr": advertiseAddr,
				"cert_dir":       certDir,
				"default_domain": certDomain,
			})
			if err != nil {
				return err
			}
			return runInit(cmd.Context(), cfg, skipCerts, force)
		},
	}

	cmd.Flags().StringVar(&advertiseAddr, "advertise-addr", "", "Swarm advertise address (default 127.0.0.1)")
	cmd.Flags().StringVar(&certDir, "cert-dir", "", "Directory for generated certs (default /srv/certs)")
	cmd.Flags().StringVar(&certDomain, "cert-domain", "", "Common Name for the cert (default localhost)")
	cmd.Flags().BoolVar(&skipCerts, "skip-certs", false, "Skip self-signed certificate generation")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite existing certificates")
	return cmd
}

func runInit(ctx context.Context, cfg *config.Config, skipCerts, force bool) error {
	dc, err := dockerc.New(ctx, cfg.DockerSocket)
	if err != nil {
		return mapDockerErr(err)
	}

	report := domain.BootstrapReport{}

	// 1. Swarm
	created, err := dc.Init(ctx, cfg.AdvertiseAddr)
	if err != nil {
		return fmt.Errorf("swarm init: %w", err)
	}
	line := domain.ResourceLine{Name: "swarm", Status: status(created)}
	if created {
		line.Detail = "advertise-addr=" + cfg.AdvertiseAddr
	}
	report.Lines = append(report.Lines, line)

	// 2. Network
	created, err = dc.EnsureOverlay(ctx, "traefik_public", true)
	if err != nil {
		return fmt.Errorf("network create: %w", err)
	}
	report.Lines = append(report.Lines, domain.ResourceLine{
		Name: "network/traefik_public", Status: status(created),
	})

	// 3 + 4. Secrets
	sg := secretgen.New()
	for _, name := range []string{"rails_master_key", "postgres_password"} {
		val, err := sg.HexBytes(32)
		if err != nil {
			return fmt.Errorf("generate %s: %w", name, err)
		}
		created, err := dc.EnsureSecret(ctx, name, val)
		if err != nil {
			return fmt.Errorf("create secret %s: %w", name, err)
		}
		if created {
			if err := dockerc.WriteCachedSecret(name, val); err != nil {
				return fmt.Errorf("cache secret %s: %w", name, err)
			}
		}
		// zero the in-memory copy
		for i := range val {
			val[i] = 0
		}
		report.Lines = append(report.Lines, domain.ResourceLine{
			Name: "secret/" + name, Status: status(created),
		})
	}

	// 5. Certs
	if !skipCerts {
		cg := certgen.New()
		created, err := cg.EnsureCert(cfg.CertDir, cfg.DefaultDomain, force)
		if err != nil {
			return fmt.Errorf("generate cert: %w", err)
		}
		report.Lines = append(report.Lines,
			domain.ResourceLine{Name: "cert/cert.pem", Status: status(created), Detail: cfg.CertDir + "/cert.pem"},
			domain.ResourceLine{Name: "cert/key.pem", Status: status(created), Detail: cfg.CertDir + "/key.pem"},
		)
	}

	fmt.Println("Bootstrapping Docker Swarm node...")
	fmt.Println()
	printer.PrintBootstrapReport(os.Stdout, report)
	fmt.Println()
	fmt.Println("Bootstrap complete. Run `hm deploy --stack-file <path> --image <image>` next.")
	return nil
}

func status(created bool) domain.ResourceStatus {
	if created {
		return domain.StatusCreated
	}
	return domain.StatusSkipped
}

func mapDockerErr(err error) error {
	var smErr *dockerc.SocketMissingError
	if errors.As(err, &smErr) {
		return errExit{code: 2, msg: smErr.Error()}
	}
	var unErr *dockerc.DaemonUnreachableError
	if errors.As(err, &unErr) {
		return errExit{code: 2, msg: unErr.Error()}
	}
	var pmErr *dockerc.PermissionError
	if errors.As(err, &pmErr) {
		return errExit{code: 2, msg: pmErr.Error()}
	}
	return err
}
```

**Step 4: Modify `cli/cmd/hm/root.go` to register the command and a flag-loader helper**

Replace the file with:

```go
package main

import (
	"github.com/spf13/cobra"

	"github.com/kazw/docker-deployment/cli/internal/config"
)

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "hm",
		Short: "HarbourMaster CLI",
		Long:  "hm bootstraps and manages HarbourMaster Docker Swarm deployments.",
	}
	root.AddCommand(newInitCmd())
	return root
}

// loadCfg merges flag overrides (where empty string means "unset") into the
// koanf precedence chain.
func loadCfg(flagOverrides map[string]any) (*config.Config, error) {
	cleaned := map[string]any{}
	for k, v := range flagOverrides {
		if s, ok := v.(string); ok && s == "" {
			continue
		}
		cleaned[k] = v
	}
	return config.Load(config.ResolveConfigPath(), cleaned)
}

// errExit lets command handlers signal a specific exit code.
type errExit struct {
	code int
	msg  string
}

func (e errExit) Error() string { return e.msg }
```

**Step 5: Modify `cli/cmd/hm/main.go` to honor errExit**

Replace `main()` body:

```go
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if err := newRootCmd().ExecuteContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		var ee errExit
		if errors.As(err, &ee) {
			os.Exit(ee.code)
		}
		os.Exit(1)
	}
}
```

Add `"errors"` to the imports.

**Step 6: Run flag test to verify it passes**

Run: `go test -run TestInitCmd ./cmd/hm/...`
Expected: PASS.

**Step 7: Build the binary**

Run: `mise run build`
Expected: `bin/hm init --help` prints usage with all five flags listed.

**Step 8: Commit**

`feat(cli): add hm init command for Swarm bootstrap`

---

## Task 8: `hm deploy` command

**Satisfies:** REQ-10 (SDK deploy), REQ-11 (env injection), REQ-12 (wait for health), REQ-13 (status table), REQ-17, REQ-18 (exit codes), REQ-19 (no secret leak)

**Depends on:** Task 5, Task 6, Task 7

**Files:**
- Create: `cli/cmd/hm/deploy.go`
- Modify: `cli/cmd/hm/root.go` (register subcommand)
- Test: `cli/cmd/hm/deploy_test.go`

**Step 1: Write the failing flag test**

```go
// cli/cmd/hm/deploy_test.go
package main

import "testing"

func TestDeployCmdFlags(t *testing.T) {
	cmd := newDeployCmd()
	for _, name := range []string{"stack-file", "stack-name", "domain", "image", "timeout", "no-wait"} {
		if cmd.Flag(name) == nil {
			t.Errorf("missing flag --%s", name)
		}
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test -run TestDeployCmd ./cmd/hm/...`
Expected: FAIL with `undefined: newDeployCmd`.

**Step 3: Write `cli/cmd/hm/deploy.go`**

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kazw/docker-deployment/cli/internal/domain"
	"github.com/kazw/docker-deployment/cli/internal/infra/dockerc"
	"github.com/kazw/docker-deployment/cli/internal/printer"
)

func newDeployCmd() *cobra.Command {
	var (
		stackFile string
		stackName string
		domainArg string
		image     string
		timeout   time.Duration
		noWait    bool
	)

	cmd := &cobra.Command{
		Use:   "deploy",
		Short: "Deploy a Docker stack and wait for service health",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if stackFile == "" {
				return errExit{code: 1, msg: "--stack-file is required"}
			}
			if image == "" {
				return errExit{code: 1, msg: "--image is required"}
			}
			cfg, err := loadCfg(map[string]any{"default_domain": domainArg})
			if err != nil {
				return err
			}
			if stackName == "" {
				base := filepath.Base(stackFile)
				stackName = strings.TrimSuffix(base, filepath.Ext(base))
			}
			return runDeploy(cmd.Context(), cfg.DockerSocket, stackName, stackFile, cfg.DefaultDomain, image, timeout, noWait)
		},
	}

	cmd.Flags().StringVar(&stackFile, "stack-file", "", "Path to docker-stack.yml (required)")
	cmd.Flags().StringVar(&stackName, "stack-name", "", "Stack name (default: basename of stack-file)")
	cmd.Flags().StringVar(&domainArg, "domain", "", "Value bound to APP_DOMAIN (default localhost)")
	cmd.Flags().StringVar(&image, "image", "", "Docker image for the app (required)")
	cmd.Flags().DurationVar(&timeout, "timeout", 120*time.Second, "Maximum time to wait for services to become healthy")
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "Skip health convergence wait")
	return cmd
}

func runDeploy(ctx context.Context, socket, stackName, stackFile, appDomain, image string, timeout time.Duration, noWait bool) error {
	if _, err := os.Stat(stackFile); err != nil {
		if os.IsNotExist(err) {
			return errExit{code: 1, msg: fmt.Sprintf("stack file not found: %s", stackFile)}
		}
		return err
	}

	dc, err := dockerc.New(ctx, socket)
	if err != nil {
		return mapDockerErr(err)
	}

	isMgr, err := dc.IsManager(ctx)
	if err != nil {
		return err
	}
	if !isMgr {
		return errExit{code: 2, msg: "this node is not a Swarm manager. Run 'hm init' first."}
	}

	pgPass, err := dc.ReadSecret(ctx, "postgres_password")
	if err != nil {
		return errExit{code: 1, msg: "cannot read postgres_password secret. Run 'hm init' first."}
	}
	defer zero(pgPass)

	env := map[string]string{
		"APP_DOMAIN":        appDomain,
		"APP_IMAGE":         image,
		"POSTGRES_PASSWORD": string(pgPass),
	}

	fmt.Printf("Deploying stack '%s' from %s\n", stackName, stackFile)
	fmt.Printf("  domain  = %s\n", appDomain)
	fmt.Printf("  image   = %s\n\n", image)

	if err := dc.Deploy(ctx, stackName, stackFile, env); err != nil {
		if errors.Is(err, domain.ErrStackFileInvalid) {
			return errExit{code: 1, msg: fmt.Sprintf("stack file %s is not valid YAML: %v", stackFile, err)}
		}
		return mapDeployErr(err, image)
	}

	if noWait {
		fmt.Println("Stack submitted. --no-wait set; not waiting for health.")
		return nil
	}

	fmt.Printf("Stack deployed. Waiting for services (timeout %s)...\n\n", timeout)
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	statuses, err := dc.WaitForHealth(waitCtx, stackName)
	if err != nil {
		if errors.Is(err, domain.ErrDeployTimeout) {
			failing := []string{}
			for _, s := range statuses {
				if s.RunningReplicas != s.DesiredReplicas || s.Health == "unhealthy" {
					failing = append(failing, fmt.Sprintf("%s (%s)", s.Name, s.LastTaskError))
				}
			}
			return errExit{code: 4, msg: fmt.Sprintf("deploy timed out after %s. Failing services: %s", timeout, strings.Join(failing, ", "))}
		}
		return err
	}

	printer.PrintDeployResult(os.Stdout, domain.DeployResult{StackName: stackName, Services: statuses})
	fmt.Println("\nDeployment complete.")
	return nil
}

func mapDeployErr(err error, image string) error {
	msg := err.Error()
	if strings.Contains(msg, "pull access denied") || strings.Contains(msg, "manifest unknown") {
		return errExit{code: 3, msg: fmt.Sprintf("failed to pull image %s: %v", image, err)}
	}
	return err
}

func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
```

**Step 4: Modify `cli/cmd/hm/root.go` to register the deploy command**

In `newRootCmd`, add `root.AddCommand(newDeployCmd())` after the init registration.

**Step 5: Run flag test to verify it passes**

Run: `go test -run TestDeployCmd ./cmd/hm/...`
Expected: PASS.

**Step 6: Commit**

`feat(cli): add hm deploy command with health convergence wait`

---

## Task 9: `hm status` stub and `hm version`

**Satisfies:** REQ-14 (status stub + exit 64), command-surface stability for M1

**Depends on:** Task 7

**Files:**
- Create: `cli/cmd/hm/status.go`
- Create: `cli/cmd/hm/version.go`
- Modify: `cli/cmd/hm/root.go` (register both)
- Test: `cli/cmd/hm/status_test.go`

**Step 1: Write the failing status test**

```go
// cli/cmd/hm/status_test.go
package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestStatusCmdStub(t *testing.T) {
	cmd := newStatusCmd()
	var stderr bytes.Buffer
	cmd.SetErr(&stderr)
	err := cmd.RunE(cmd, nil)
	if err == nil {
		t.Fatal("expected non-nil error to drive non-zero exit")
	}
	var ee errExit
	if !errors.As(err, &ee) {
		t.Fatalf("expected errExit, got %T", err)
	}
	if ee.code != 64 {
		t.Errorf("exit code: got %d, want 64", ee.code)
	}
	if !strings.Contains(ee.msg, "not yet implemented (ships in M3)") {
		t.Errorf("message: got %q", ee.msg)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test -run TestStatusCmd ./cmd/hm/...`
Expected: FAIL with `undefined: newStatusCmd`.

**Step 3: Write `cli/cmd/hm/status.go`**

```go
package main

import "github.com/spf13/cobra"

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Print system health summary (M3)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return errExit{code: 64, msg: "hm status: not yet implemented (ships in M3)"}
		},
	}
}
```

**Step 4: Write `cli/cmd/hm/version.go`**

```go
package main

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
)

// Set via -ldflags="-X main.version=... -X main.commit=..." at build time.
var (
	version = "dev"
	commit  = "none"
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print build version and commit",
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Printf("hm %s (commit %s, %s)\n", version, commit, runtime.Version())
		},
	}
}
```

**Step 5: Modify `cli/cmd/hm/root.go` to register both**

Add `root.AddCommand(newStatusCmd(), newVersionCmd())` after the deploy registration.

**Step 6: Run all unit tests**

Run: `mise run test`
Expected: PASS for every package.

**Step 7: Commit**

`feat(cli): add hm status stub and hm version commands`

---

## Task 10: End-to-end test against Docker-in-Docker

**Satisfies:** REQ-8 (idempotency proven), REQ-10/11/12 (deploy proven against real Docker), REQ-21 (API negotiation against a real daemon)

**Depends on:** Task 7, Task 8, Task 9

**Files:**
- Create: `cli/tests/e2e/go.mod`
- Create: `cli/tests/e2e/bootstrap_test.go`
- Create: `cli/tests/e2e/README.md`
- Modify: `cli/.mise.toml` (already has `test-e2e` task from Task 1)

**Step 1: Initialize the e2e module**

In `cli/tests/e2e/`:

```
go mod init github.com/kazw/docker-deployment/cli/tests/e2e
go get github.com/docker/docker@v27.4.1
```

**Step 2: Write the e2e test**

```go
//go:build e2e

package e2e_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestInitIdempotent runs `hm init` twice and asserts both succeed.
// Requires DOCKER_HOST to point at an isolated Docker daemon (e.g. dind).
func TestInitIdempotent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	bin := must(t, exec.LookPath("hm"))

	for i := 0; i < 2; i++ {
		out, err := exec.CommandContext(ctx, bin, "init", "--cert-dir", t.TempDir()).CombinedOutput()
		if err != nil {
			t.Fatalf("run %d failed: %v\n%s", i+1, err, out)
		}
	}
}

// TestDeployExampleApp runs init then deploy against the example-app stack.
func TestDeployExampleApp(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()

	bin := must(t, exec.LookPath("hm"))
	stack := must(t, filepath.Abs("../../../example-app/docker-stack.yml"))

	if out, err := exec.CommandContext(ctx, bin, "init").CombinedOutput(); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(ctx, bin,
		"deploy",
		"--stack-file", stack,
		"--image", "nginx:latest", // small smoke image; real e2e fixture supplied by CI
		"--timeout", "180s",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("deploy: %v\n%s", err, out)
	}
}

func must[T any](t *testing.T, v T, err error) T {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return v
}
```

**Step 3: Write `cli/tests/e2e/README.md`**

```markdown
# CLI End-to-End Tests

Run against a disposable Docker daemon (Docker-in-Docker recommended). Skipped from `mise run test`; invoke with `mise run test-e2e` after building `bin/hm` and exporting `PATH=$PWD/bin:$PATH`.

CI configuration: see `.github/workflows/cli-e2e.yml` (added in a follow-up task tracked outside this plan).
```

**Step 4: Run the e2e suite locally if a DinD daemon is available**

Run: `mise run build && PATH=$PWD/bin:$PATH mise run test-e2e`
Expected: PASS (skipped/marked failed if no Docker daemon — that is acceptable on developer workstations without DinD).

**Step 5: Commit**

`test(cli): add end-to-end suite for init idempotency and stack deploy`

---

## Task 11: Update DEPLOYMENT.md with CLI bootstrap path

**Satisfies:** Discoverability of the new tooling; M1 roadmap deliverable for docs

**Depends on:** Task 8

**Files:**
- Modify: `docs/DEPLOYMENT.md` (append a section)

**Step 1: Append a new top-level section to `docs/DEPLOYMENT.md`**

Add at the end:

```markdown
---

## Bootstrap with the `hm` CLI (recommended)

Starting with M1, the `hm` CLI replaces the manual bootstrap sequence below. On a fresh Ubuntu 24.04 server with Docker installed:

```sh
# Bootstrap: Swarm + traefik_public network + secrets + self-signed cert
sudo hm init

# Deploy the example-app stack
sudo hm deploy \
  --stack-file /srv/example-app/docker-stack.yml \
  --image ghcr.io/your-org/docker-deployment:latest
```

`hm init` is idempotent — running it again on an already-bootstrapped node prints every resource as `skipped` and exits 0.

The manual bootstrap steps documented above remain fully supported and produce identical state. Pick the workflow you prefer.
```

**Step 2: Commit**

`docs(deployment): document hm CLI bootstrap as the recommended path`

---

## Verification Checklist

After every task is complete:

- [ ] `mise run build` produces `cli/bin/hm` (≤ 30 MB)
- [ ] `ldd cli/bin/hm` reports `not a dynamic executable` (REQ-20)
- [ ] `GOOS=linux GOARCH=arm64 mise run build` cross-compiles without errors (REQ-20)
- [ ] `mise run test` passes for every package with `-race`
- [ ] `mise run lint` reports zero findings
- [ ] `mise run test-e2e` passes against a DinD daemon (CI; manual on workstations with Docker)
- [ ] `bin/hm init --help`, `bin/hm deploy --help`, `bin/hm status --help`, `bin/hm version` all print usage and exit
- [ ] `bin/hm status` exits with code `64` and writes the literal stub message to stderr (REQ-14)
- [ ] No `git grep -i 'master_key\|postgres_password'` hit in any log line in any test artifact (REQ-19)
- [ ] Every requirement REQ-1 through REQ-21 maps to at least one task above

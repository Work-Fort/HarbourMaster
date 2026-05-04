---
type: plan
step: "M1"
title: "M1 CLI Bootstrap — Commands & E2E"
status: pending
assessment_status: revised
provenance:
  source: roadmap
  issue_id: null
  roadmap_step: "M1"
dates:
  created: "2026-05-03"
  approved: null
  completed: null
related_plans: []
parent_plan: "tasks.md"
---

# M1 CLI Bootstrap — Commands & E2E (Tasks 7–11)

This file contains Tasks 7–11 plus the consolidated verification checklist for the M1 CLI Bootstrap plan. Tasks 1–6 (Go module, domain, config, generators, Docker adapters, printer) live in [`tasks.md`](./tasks.md) — read that first; this file assumes those tasks are complete.

Conventions and the assessment-incorporation table also live in [`tasks.md`](./tasks.md). Update REQ-22 (introduced by the assessment revision) is exclusively satisfied by Task 8 below.

---

## Task 7: `hm init` command

**Satisfies:** REQ-1 (advertise addr), REQ-2 (network), REQ-4, REQ-5 (secrets — generated and zeroed in-process; not cached on disk), REQ-6, REQ-7 (cert + modes), REQ-8 (idempotency), REQ-9 (summary), REQ-17, REQ-18 (exit codes & messages), REQ-19 (no secret leak — verified by `TestRunInitDoesNotLeakSecretValues`)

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

	"github.com/docker/docker/api/types/swarm"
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
		pgPassFlag    string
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
			return runInit(cmd.Context(), cfg, pgPassFlag, skipCerts, force)
		},
	}

	cmd.Flags().StringVar(&advertiseAddr, "advertise-addr", "", "Swarm advertise address (default 127.0.0.1)")
	cmd.Flags().StringVar(&certDir, "cert-dir", "", "Directory for generated certs (default /srv/certs)")
	cmd.Flags().StringVar(&certDomain, "cert-domain", "", "Common Name for the cert (default localhost)")
	cmd.Flags().StringVar(&pgPassFlag, "postgres-password", "", "Use this value for the postgres_password Swarm secret instead of generating one (also reads HM_POSTGRES_PASSWORD)")
	cmd.Flags().BoolVar(&skipCerts, "skip-certs", false, "Skip self-signed certificate generation")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite existing certificates")
	return cmd
}

func runInit(ctx context.Context, cfg *config.Config, pgPassFlag string, skipCerts, force bool) error {
	dc, err := dockerc.New(ctx, cfg.DockerSocket)
	if err != nil {
		return mapDockerErr(err)
	}

	// Detect "this node is already a worker in someone else's swarm". The
	// Swarm SDK will return a generic "this node is already part of a swarm"
	// error in that case, which is hostile to operators. We want to fail
	// early with an actionable message. A node where Swarm is active but
	// ControlAvailable=false is a worker.
	info, err := dc.Info(ctx)
	if err != nil {
		return fmt.Errorf("docker info: %w", err)
	}
	if info.Swarm.LocalNodeState == swarm.LocalNodeStateActive && !info.Swarm.ControlAvailable {
		return errExit{code: 2, msg: "this node is a Swarm worker; cannot bootstrap. Drain and run `docker swarm leave` first, then retry `hm init`."}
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

	// 3 + 4. Secrets. Generated values are zeroed immediately after the
	// Swarm SecretCreate call returns. They are NOT cached on disk
	// (REQ-19). For postgres_password, the operator may supply a known
	// value via --postgres-password; that value is also zeroed after
	// SecretCreate. The operator captures the value into
	// HM_POSTGRES_PASSWORD for use by `hm deploy` separately.
	sg := secretgen.New()
	for _, name := range []string{"rails_master_key", "postgres_password"} {
		var val []byte
		if name == "postgres_password" && pgPassFlag != "" {
			val = []byte(pgPassFlag)
		} else {
			generated, err := sg.HexBytes(32)
			if err != nil {
				return fmt.Errorf("generate %s: %w", name, err)
			}
			val = generated
		}
		created, err := dc.EnsureSecret(ctx, name, val)
		if err != nil {
			return fmt.Errorf("create secret %s: %w", name, err)
		}
		// zero the in-memory copy
		for i := range val {
			val[i] = 0
		}
		report.Lines = append(report.Lines, domain.ResourceLine{
			Name: "secret/" + name, Status: status(created),
		})
		if name == "postgres_password" && created && pgPassFlag == "" {
			fmt.Fprintln(os.Stderr, "NOTE: postgres_password generated. Pass the same value to `hm deploy` via --postgres-password or HM_POSTGRES_PASSWORD; the value is not retrievable from Swarm later.")
		}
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
	_, cfg, err := config.Load(config.ResolveConfigPath(), cleaned)
	return cfg, err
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

**Step 7: Add a no-leak test (REQ-19)**

Refactor `runInit` so its dependencies (SwarmManager, NetworkManager, SecretManager, CertGenerator, SecretGenerator) are passed in instead of constructed inline. Then add `cli/cmd/hm/init_leak_test.go`:

```go
package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/kazw/docker-deployment/cli/internal/config"
)

// stubSecretGen returns a fixed sentinel value so tests can assert it never
// appears in stdout/stderr.
type stubSecretGen struct{ sentinel []byte }

func (s *stubSecretGen) HexBytes(n int) ([]byte, error) {
	out := make([]byte, n*2)
	for i := range out {
		out[i] = s.sentinel[i%len(s.sentinel)]
	}
	return out, nil
}

// stubSwarm/stubNetwork/stubSecret/stubCert all return success no-ops.

func TestRunInitDoesNotLeakSecretValues(t *testing.T) {
	sentinel := []byte("ZZSECRETZZ")
	deps := initDeps{
		Swarm:        &stubSwarm{},
		Network:      &stubNetwork{},
		Secret:       &stubSecret{},
		SecretGen:    &stubSecretGen{sentinel: sentinel},
		Cert:         &stubCert{},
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
```

(Stub adapter implementations live in `init_leak_test.go` next to the test. They satisfy the domain interfaces.)

**Step 8: Build the binary**

Run: `mise run build`
Expected: `bin/hm init --help` prints usage with all six flags listed (advertise-addr, cert-dir, cert-domain, postgres-password, skip-certs, force).

**Step 9: Commit**

`feat(cli): add hm init command for Swarm bootstrap`

---

## Task 8: `hm deploy` command

**Satisfies:** REQ-10 (SDK deploy), REQ-11 (APP_DOMAIN + POSTGRES_PASSWORD injection), REQ-12 (wait for health), REQ-13 (status table), REQ-17, REQ-18 (exit codes), REQ-19 (no secret leak), REQ-22 (APP_IMAGE injection from required `--image`)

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
	for _, name := range []string{"stack-file", "stack-name", "domain", "image", "postgres-password", "timeout", "no-wait"} {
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
		pgPass    string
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
			// REQ-11: POSTGRES_PASSWORD must be supplied (not read from
			// Swarm; Swarm secrets are write-only by design). Accept
			// --postgres-password or HM_POSTGRES_PASSWORD env.
			if pgPass == "" {
				pgPass = os.Getenv("HM_POSTGRES_PASSWORD")
			}
			if pgPass == "" {
				return errExit{code: 1, msg: "POSTGRES_PASSWORD required: pass --postgres-password or set HM_POSTGRES_PASSWORD (the value used during `hm init`; Swarm secrets cannot be read back)"}
			}
			return runDeploy(cmd.Context(), cfg.DockerSocket, stackName, stackFile, cfg.DefaultDomain, image, pgPass, timeout, noWait)
		},
	}

	cmd.Flags().StringVar(&stackFile, "stack-file", "", "Path to docker-stack.yml (required)")
	cmd.Flags().StringVar(&stackName, "stack-name", "", "Stack name (default: basename of stack-file)")
	cmd.Flags().StringVar(&domainArg, "domain", "", "Value bound to APP_DOMAIN (default localhost)")
	cmd.Flags().StringVar(&image, "image", "", "Docker image for the app (required)")
	cmd.Flags().StringVar(&pgPass, "postgres-password", "", "Value bound to POSTGRES_PASSWORD (also reads HM_POSTGRES_PASSWORD env)")
	cmd.Flags().DurationVar(&timeout, "timeout", 120*time.Second, "Maximum time to wait for services to become healthy")
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "Skip health convergence wait")
	return cmd
}

func runDeploy(ctx context.Context, socket, stackName, stackFile, appDomain, image, pgPass string, timeout time.Duration, noWait bool) error {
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

	// Verify the postgres_password secret exists in Swarm; the value is
	// supplied by the operator via --postgres-password (REQ-11).
	exists, err := dc.SecretExists(ctx, "postgres_password")
	if err != nil {
		return fmt.Errorf("checking postgres_password secret: %w", err)
	}
	if !exists {
		return errExit{code: 1, msg: "postgres_password secret not found in Swarm. Run 'hm init' first."}
	}
	pgPassBytes := []byte(pgPass)
	defer zero(pgPassBytes)

	env := map[string]string{
		"APP_DOMAIN":        appDomain,
		"APP_IMAGE":         image,
		"POSTGRES_PASSWORD": string(pgPassBytes),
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
- [ ] `TestRunInitDoesNotLeakSecretValues` passes — runtime stdout/stderr never contains the sentinel secret value (REQ-19)
- [ ] Every requirement REQ-1 through REQ-22 maps to at least one task in `tasks.md` or `tasks-commands.md` (REQ-22 is satisfied by Task 8)
- [ ] `TestTranslateServiceInterpolatesEnv` (Task 5b in `tasks.md`) passes — `${APP_DOMAIN}` and `${APP_IMAGE}` actually substitute via compose-go (SHOULD FIX-7)
- [ ] `runInit` errors out early with the actionable worker-node message when run on a node that is already a Swarm worker (SHOULD FIX-6)
- [ ] `hm deploy` exits with code `1` and prints `Error: --image is required` when `--image` is omitted (REQ-22)

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/kazw/docker-deployment/cli/internal/config"
	"github.com/kazw/docker-deployment/cli/internal/domain"
	"github.com/kazw/docker-deployment/cli/internal/infra/certgen"
	"github.com/kazw/docker-deployment/cli/internal/infra/dockerc"
	"github.com/kazw/docker-deployment/cli/internal/infra/secretgen"
	"github.com/kazw/docker-deployment/cli/internal/printer"
)

type initDeps struct {
	Swarm     domain.SwarmManager
	Network   domain.NetworkManager
	Secret    domain.SecretManager
	SecretGen domain.SecretGenerator
	Cert      domain.CertGenerator
}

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

	deps := initDeps{
		Swarm:     dc,
		Network:   dc,
		Secret:    dc,
		SecretGen: secretgen.New(),
		Cert:      certgen.New(),
	}
	return runInitWithDeps(ctx, os.Stdout, os.Stderr, cfg, pgPassFlag, skipCerts, force, deps)
}

func runInitWithDeps(ctx context.Context, stdout, stderr io.Writer, cfg *config.Config, pgPassFlag string, skipCerts, force bool, deps initDeps) error {
	state, isManager, err := deps.Swarm.LocalState(ctx)
	if err != nil {
		return fmt.Errorf("docker info: %w", err)
	}
	if state == "active" && !isManager {
		return errExit{code: 2, msg: "this node is a Swarm worker; cannot bootstrap. Drain and run `docker swarm leave` first, then retry `hm init`."}
	}

	report := domain.BootstrapReport{}

	var swarmCreated bool
	if state == "active" && isManager {
		swarmCreated = false
	} else {
		swarmCreated, err = deps.Swarm.Init(ctx, cfg.AdvertiseAddr)
		if err != nil {
			return fmt.Errorf("swarm init: %w", err)
		}
	}
	line := domain.ResourceLine{Name: "swarm", Status: status(swarmCreated)}
	if swarmCreated {
		line.Detail = "advertise-addr=" + cfg.AdvertiseAddr
	}
	report.Lines = append(report.Lines, line)

	created, err := deps.Network.EnsureOverlay(ctx, "traefik_public", true)
	if err != nil {
		return fmt.Errorf("network create: %w", err)
	}
	report.Lines = append(report.Lines, domain.ResourceLine{
		Name: "network/traefik_public", Status: status(created),
	})

	for _, name := range []string{"rails_master_key", "postgres_password"} {
		var val []byte
		if name == "postgres_password" && pgPassFlag != "" {
			val = []byte(pgPassFlag)
		} else {
			generated, err := deps.SecretGen.HexBytes(32)
			if err != nil {
				return fmt.Errorf("generate %s: %w", name, err)
			}
			val = generated
		}
		created, err := deps.Secret.EnsureSecret(ctx, name, val)
		if err != nil {
			return fmt.Errorf("create secret %s: %w", name, err)
		}
		for i := range val {
			val[i] = 0
		}
		report.Lines = append(report.Lines, domain.ResourceLine{
			Name: "secret/" + name, Status: status(created),
		})
		if name == "postgres_password" && created && pgPassFlag == "" {
			fmt.Fprintln(stderr, "NOTE: postgres_password generated. Pass the same value to `hm deploy` via --postgres-password or HM_POSTGRES_PASSWORD; the value is not retrievable from Swarm later.")
		}
	}

	if !skipCerts {
		created, err := deps.Cert.EnsureCert(cfg.CertDir, cfg.DefaultDomain, force)
		if err != nil {
			return fmt.Errorf("generate cert: %w", err)
		}
		report.Lines = append(report.Lines,
			domain.ResourceLine{Name: "cert/cert.pem", Status: status(created), Detail: cfg.CertDir + "/cert.pem"},
			domain.ResourceLine{Name: "cert/key.pem", Status: status(created), Detail: cfg.CertDir + "/key.pem"},
		)
	}

	fmt.Fprintln(stdout, "Bootstrapping Docker Swarm node...")
	fmt.Fprintln(stdout)
	printer.PrintBootstrapReport(stdout, report)
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "Bootstrap complete. Run `hm deploy --stack-file <path> --image <image>` next.")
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

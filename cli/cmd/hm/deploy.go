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

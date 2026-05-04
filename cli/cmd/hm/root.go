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
	root.AddCommand(newDeployCmd())
	root.AddCommand(newStatusCmd(), newVersionCmd())
	return root
}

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

type errExit struct {
	code int
	msg  string
}

func (e errExit) Error() string { return e.msg }

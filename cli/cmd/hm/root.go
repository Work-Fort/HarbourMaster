package main

import "github.com/spf13/cobra"

func newRootCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "hm",
		Short: "HarbourMaster CLI",
		Long:  "hm bootstraps and manages HarbourMaster Docker Swarm deployments.",
	}
}

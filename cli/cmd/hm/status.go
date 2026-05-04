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

package main

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
)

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

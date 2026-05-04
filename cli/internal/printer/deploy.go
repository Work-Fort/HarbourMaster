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
		if s.LastTaskError != "" {
			fmt.Fprintf(w, "    last error: %s\n", s.LastTaskError)
		}
	}
}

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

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

func TestPrintDeployResultIncludesLastError(t *testing.T) {
	r := domain.DeployResult{
		Services: []domain.ServiceStatus{
			{Name: "web", RunningReplicas: 0, DesiredReplicas: 1, TaskState: "failed", Health: "unhealthy", LastTaskError: "image pull failed"},
		},
	}
	var buf bytes.Buffer
	PrintDeployResult(&buf, r)
	out := buf.String()

	if !strings.Contains(out, "0/1") {
		t.Errorf("missing replica count in: %s", out)
	}
	if !strings.Contains(out, "image pull failed") {
		t.Errorf("missing last error in: %s", out)
	}
}

package printer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/kazw/docker-deployment/cli/internal/domain"
)

func TestPrintBootstrapReportContainsAllResources(t *testing.T) {
	rep := domain.BootstrapReport{Lines: []domain.ResourceLine{
		{Name: "swarm", Status: domain.StatusCreated, Detail: "advertise-addr=127.0.0.1"},
		{Name: "network/traefik_public", Status: domain.StatusSkipped},
		{Name: "secret/rails_master_key", Status: domain.StatusCreated},
		{Name: "secret/postgres_password", Status: domain.StatusSkipped},
		{Name: "cert/cert.pem", Status: domain.StatusCreated, Detail: "/srv/certs/cert.pem"},
		{Name: "cert/key.pem", Status: domain.StatusCreated, Detail: "/srv/certs/key.pem"},
	}}

	var buf bytes.Buffer
	PrintBootstrapReport(&buf, rep)
	out := buf.String()

	for _, want := range []string{
		"swarm", "created", "advertise-addr=127.0.0.1",
		"network/traefik_public", "skipped",
		"secret/rails_master_key", "secret/postgres_password",
		"cert/cert.pem", "/srv/certs/cert.pem",
		"cert/key.pem", "/srv/certs/key.pem",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n%s", want, out)
		}
	}
}

func TestPrintBootstrapReportEmpty(t *testing.T) {
	var buf bytes.Buffer
	PrintBootstrapReport(&buf, domain.BootstrapReport{})
	if buf.Len() != 0 {
		t.Errorf("empty report should produce no output, got %q", buf.String())
	}
}

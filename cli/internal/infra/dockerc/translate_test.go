package dockerc

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/compose-spec/compose-go/v2/cli"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/swarm"
)

type stubResolver struct {
	networks map[string]string
	secrets  map[string]string
}

func (s stubResolver) networkID(_ context.Context, name string) (string, error) {
	if id, ok := s.networks[name]; ok {
		return id, nil
	}
	return "", fmt.Errorf("network %q not found", name)
}

func (s stubResolver) secretID(_ context.Context, name string) (string, error) {
	if id, ok := s.secrets[name]; ok {
		return id, nil
	}
	return "", fmt.Errorf("secret %q not found", name)
}

func loadFixture(t *testing.T, env map[string]string) *types.Project {
	t.Helper()
	envSlice := []string{}
	for k, v := range env {
		envSlice = append(envSlice, k+"="+v)
	}
	opts, err := cli.NewProjectOptions(
		[]string{"testdata/example-stack.yml"},
		cli.WithName("example"),
		cli.WithEnv(envSlice),
		cli.WithResolvedPaths(false),
		cli.WithInterpolation(true),
	)
	if err != nil {
		t.Fatalf("project options: %v", err)
	}
	project, err := cli.ProjectFromOptions(context.Background(), opts)
	if err != nil {
		t.Fatalf("loading project: %v", err)
	}
	return project
}

func TestTranslateServiceMapsHealthcheckReplicasAndLabels(t *testing.T) {
	project := loadFixture(t, map[string]string{"APP_DOMAIN": "x.local"})
	r := stubResolver{
		networks: map[string]string{"traefik_public": "net-id-1"},
		secrets:  map[string]string{"rails_master_key": "sec-id-1"},
	}

	web, ok := project.Services["web"]
	if !ok {
		t.Fatalf("web service missing from fixture; have %v", project.ServiceNames())
	}

	spec, err := translateService(context.Background(), r, "example", "web", web)
	if err != nil {
		t.Fatalf("translateService: %v", err)
	}

	if spec.Annotations.Name != "example_web" {
		t.Errorf("Name: got %q, want example_web", spec.Annotations.Name)
	}
	if got := spec.Annotations.Labels[StackLabel]; got != "example" {
		t.Errorf("stack label: got %q, want example", got)
	}
	if got := spec.Annotations.Labels["com.example.tier"]; got != "frontend" {
		t.Errorf("deploy label: got %q, want frontend", got)
	}
	if spec.Mode.Replicated == nil || spec.Mode.Replicated.Replicas == nil {
		t.Fatal("Mode.Replicated.Replicas not set")
	}
	if *spec.Mode.Replicated.Replicas != 2 {
		t.Errorf("replicas: got %d, want 2", *spec.Mode.Replicated.Replicas)
	}

	cs := spec.TaskTemplate.ContainerSpec
	if cs == nil {
		t.Fatal("ContainerSpec nil")
	}
	if cs.Image != "example/web:latest" {
		t.Errorf("image: got %q", cs.Image)
	}
	if cs.Healthcheck == nil {
		t.Fatal("Healthcheck nil")
	}
	if got := cs.Healthcheck.Test; len(got) < 2 || got[0] != "CMD" {
		t.Errorf("healthcheck test: got %v", got)
	}

	if len(spec.TaskTemplate.Networks) != 1 || spec.TaskTemplate.Networks[0].Target != "net-id-1" {
		t.Errorf("networks: got %+v, want one entry resolved to net-id-1", spec.TaskTemplate.Networks)
	}
	if len(cs.Secrets) != 1 || cs.Secrets[0].SecretID != "sec-id-1" {
		t.Errorf("secrets: got %+v", cs.Secrets)
	}
	if cs.Secrets[0].SecretName != "rails_master_key" {
		t.Errorf("secret name: got %q", cs.Secrets[0].SecretName)
	}

	if spec.EndpointSpec == nil || len(spec.EndpointSpec.Ports) != 1 {
		t.Fatalf("EndpointSpec.Ports: got %+v", spec.EndpointSpec)
	}
	if got := spec.EndpointSpec.Ports[0]; got.TargetPort != 3000 || got.PublishedPort != 80 {
		t.Errorf("port: got %+v", got)
	}

	if spec.TaskTemplate.RestartPolicy == nil {
		t.Fatal("RestartPolicy nil")
	}
	if string(spec.TaskTemplate.RestartPolicy.Condition) != "on-failure" {
		t.Errorf("restart condition: got %q", spec.TaskTemplate.RestartPolicy.Condition)
	}
}

func TestTranslateServiceInterpolatesEnv(t *testing.T) {
	project := loadFixture(t, map[string]string{"APP_DOMAIN": "x.local"})
	r := stubResolver{
		networks: map[string]string{"traefik_public": "net-id-1"},
		secrets:  map[string]string{"rails_master_key": "sec-id-1"},
	}

	web := project.Services["web"]
	spec, err := translateService(context.Background(), r, "example", "web", web)
	if err != nil {
		t.Fatalf("translateService: %v", err)
	}

	if got := spec.Annotations.Labels["traefik.host"]; got != "x.local" {
		t.Errorf("interpolated label: got %q, want x.local", got)
	}

	wantEnvKV := "APP_DOMAIN=x.local"
	found := false
	for _, kv := range spec.TaskTemplate.ContainerSpec.Env {
		if kv == wantEnvKV {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("env missing %q; got %v", wantEnvKV, spec.TaskTemplate.ContainerSpec.Env)
	}
}

func TestTranslateServiceMinimal(t *testing.T) {
	project := loadFixture(t, map[string]string{"APP_DOMAIN": "x.local"})
	r := stubResolver{}

	r.networks = map[string]string{"default": "net-default"}
	worker, ok := project.Services["worker"]
	if !ok {
		t.Fatal("worker service missing")
	}
	spec, err := translateService(context.Background(), r, "example", "worker", worker)
	if err != nil {
		t.Fatalf("translateService: %v", err)
	}
	if spec.Annotations.Name != "example_worker" {
		t.Errorf("name: got %q", spec.Annotations.Name)
	}
	if spec.TaskTemplate.ContainerSpec.Healthcheck != nil {
		t.Error("worker should have no healthcheck")
	}
	if spec.Mode.Replicated == nil || *spec.Mode.Replicated.Replicas != 1 {
		t.Error("worker replicas should be 1")
	}
}

func TestTranslateHealthcheckDisable(t *testing.T) {
	hc := &types.HealthCheckConfig{Disable: true}
	out := translateHealthcheck(hc)
	if out == nil {
		t.Fatal("translateHealthcheck returned nil")
	}
	if len(out.Test) != 1 || out.Test[0] != "NONE" {
		t.Errorf("disable: got Test=%v, want [NONE]", out.Test)
	}
}

func TestServiceHasActiveHealthcheck(t *testing.T) {
	mk := func(test []string) swarm.Service {
		var hc *container.HealthConfig
		if test != nil {
			hc = &container.HealthConfig{Test: test}
		}
		return swarm.Service{Spec: swarm.ServiceSpec{TaskTemplate: swarm.TaskSpec{
			ContainerSpec: &swarm.ContainerSpec{Healthcheck: hc},
		}}}
	}

	cases := []struct {
		name string
		svc  swarm.Service
		want bool
	}{
		{"nil_healthcheck", mk(nil), false},
		{"none_disabled", mk([]string{"NONE"}), false},
		{"empty_test", mk([]string{}), false},
		{"active_cmd", mk([]string{"CMD", "true"}), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := serviceHasActiveHealthcheck(c.svc); got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestLatestTaskPerSlot(t *testing.T) {
	now := time.Now()
	tasks := []swarm.Task{
		{Slot: 1, Status: swarm.TaskStatus{State: swarm.TaskStateShutdown, Err: "stale"}, Meta: swarm.Meta{UpdatedAt: now.Add(-1 * time.Hour)}},
		{Slot: 1, Status: swarm.TaskStatus{State: swarm.TaskStateRunning}, Meta: swarm.Meta{UpdatedAt: now}},
		{Slot: 2, Status: swarm.TaskStatus{State: swarm.TaskStateRunning}, Meta: swarm.Meta{UpdatedAt: now.Add(-30 * time.Minute)}},
	}
	latest := latestTaskPerSlot(tasks)
	if len(latest) != 2 {
		t.Fatalf("got %d slots, want 2", len(latest))
	}
	if latest[0].Slot != 1 || latest[0].Status.State != swarm.TaskStateRunning {
		t.Errorf("slot 1 latest should be the running task; got %+v", latest[0].Status)
	}
	if latest[0].Status.Err != "" {
		t.Errorf("slot 1 latest should not carry stale Err; got %q", latest[0].Status.Err)
	}

	running, state, lastErr := aggregateTasks(latest)
	if running != 2 {
		t.Errorf("running: got %d, want 2", running)
	}
	if state != "running" {
		t.Errorf("state: got %q, want running", state)
	}
	if lastErr != "" {
		t.Errorf("lastErr: got %q, want empty (stale shutdown task ignored)", lastErr)
	}
}

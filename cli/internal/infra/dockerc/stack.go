package dockerc

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/compose-spec/compose-go/v2/cli"
	composetypes "github.com/compose-spec/compose-go/v2/types"
	dockertypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/api/types/swarm"

	"github.com/kazw/docker-deployment/cli/internal/domain"
)

func (c *Client) Deploy(ctx context.Context, stackName, stackFilePath string, env map[string]string) error {
	if _, err := os.Stat(stackFilePath); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: %s", domain.ErrStackFileMissing, stackFilePath)
		}
		return err
	}

	opts, err := cli.NewProjectOptions(
		[]string{stackFilePath},
		cli.WithName(stackName),
		cli.WithEnv(envMapToSlice(env)),
		cli.WithResolvedPaths(true),
		cli.WithInterpolation(true),
	)
	if err != nil {
		return fmt.Errorf("%w: %v", domain.ErrStackFileInvalid, err)
	}
	project, err := cli.ProjectFromOptions(ctx, opts)
	if err != nil {
		return fmt.Errorf("%w: %v", domain.ErrStackFileInvalid, err)
	}

	names := make([]string, 0, len(project.Services))
	for name := range project.Services {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		if err := c.ensureService(ctx, stackName, name, project.Services[name]); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) ensureService(ctx context.Context, stackName, name string, svc composetypes.ServiceConfig) error {
	spec, err := translateService(ctx, c, stackName, name, svc)
	if err != nil {
		return err
	}

	existing, err := c.ServiceList(ctx, dockertypes.ServiceListOptions{
		Filters: filters.NewArgs(filters.Arg("name", spec.Annotations.Name)),
	})
	if err != nil {
		return fmt.Errorf("listing services: %w", err)
	}

	if len(existing) == 0 {
		if _, err := c.ServiceCreate(ctx, spec, dockertypes.ServiceCreateOptions{QueryRegistry: true}); err != nil {
			return fmt.Errorf("creating service %s: %w", name, err)
		}
		return nil
	}
	cur := existing[0]
	if _, err := c.ServiceUpdate(ctx, cur.ID, cur.Version, spec, dockertypes.ServiceUpdateOptions{QueryRegistry: true}); err != nil {
		return fmt.Errorf("updating service %s: %w", name, err)
	}
	return nil
}

func (c *Client) WaitForHealth(ctx context.Context, stackName string) ([]domain.ServiceStatus, error) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	stableSince := time.Time{}
	for {
		select {
		case <-ctx.Done():
			statuses, _ := c.snapshotServices(ctx, stackName)
			return statuses, fmt.Errorf("%w", domain.ErrDeployTimeout)
		case <-ticker.C:
			statuses, err := c.snapshotServices(ctx, stackName)
			if err != nil {
				return nil, err
			}
			if allConverged(statuses) {
				if stableSince.IsZero() {
					stableSince = time.Now()
				} else if time.Since(stableSince) >= 5*time.Second {
					return statuses, nil
				}
			} else {
				stableSince = time.Time{}
			}
		}
	}
}

func (c *Client) snapshotServices(ctx context.Context, stackName string) ([]domain.ServiceStatus, error) {
	svcs, err := c.ServiceList(ctx, dockertypes.ServiceListOptions{
		Filters: filters.NewArgs(filters.Arg("label", StackLabel+"="+stackName)),
	})
	if err != nil {
		return nil, err
	}

	out := make([]domain.ServiceStatus, 0, len(svcs))
	for _, s := range svcs {
		desired := uint64(0)
		if s.Spec.Mode.Replicated != nil && s.Spec.Mode.Replicated.Replicas != nil {
			desired = *s.Spec.Mode.Replicated.Replicas
		}

		tasks, err := c.TaskList(ctx, dockertypes.TaskListOptions{
			Filters: filters.NewArgs(filters.Arg("service", s.ID)),
		})
		if err != nil {
			return nil, err
		}

		hasHC := serviceHasActiveHealthcheck(s)
		latest := latestTaskPerSlot(tasks)
		running, state, lastErr := aggregateTasks(latest)

		health := "-"
		if hasHC {
			health = "unhealthy"
			if running > 0 && allLatestHealthy(ctx, c, latest) {
				health = "healthy"
			}
		}

		out = append(out, domain.ServiceStatus{
			Name:            strings.TrimPrefix(s.Spec.Name, stackName+"_"),
			RunningReplicas: running,
			DesiredReplicas: desired,
			TaskState:       state,
			Health:          health,
			LastTaskError:   lastErr,
		})
	}
	return out, nil
}

func serviceHasActiveHealthcheck(s swarm.Service) bool {
	cs := s.Spec.TaskTemplate.ContainerSpec
	if cs == nil || cs.Healthcheck == nil {
		return false
	}
	if len(cs.Healthcheck.Test) == 0 {
		return false
	}
	return cs.Healthcheck.Test[0] != "NONE"
}

// latestTaskPerSlot returns the most-recently-updated task for each slot,
// avoiding flaky aggregation across old shutting-down tasks during rolling
// restarts.
func latestTaskPerSlot(tasks []swarm.Task) []swarm.Task {
	bySlot := map[int]swarm.Task{}
	for _, t := range tasks {
		cur, ok := bySlot[t.Slot]
		if !ok || t.UpdatedAt.After(cur.UpdatedAt) {
			bySlot[t.Slot] = t
		}
	}
	out := make([]swarm.Task, 0, len(bySlot))
	for _, t := range bySlot {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slot < out[j].Slot })
	return out
}

func aggregateTasks(tasks []swarm.Task) (running uint64, state, lastErr string) {
	state = "pending"
	for _, t := range tasks {
		if t.Status.State == swarm.TaskStateRunning {
			running++
			if state != "failed" {
				state = "running"
			}
		}
		if t.Status.Err != "" {
			lastErr = t.Status.Err
			state = "failed"
		}
	}
	return running, state, lastErr
}

func allLatestHealthy(ctx context.Context, c *Client, tasks []swarm.Task) bool {
	any := false
	for _, t := range tasks {
		if t.Status.State != swarm.TaskStateRunning {
			continue
		}
		any = true
		h, _ := c.taskHealth(ctx, t)
		if h != "healthy" {
			return false
		}
	}
	return any
}

func (c *Client) taskHealth(ctx context.Context, t swarm.Task) (string, error) {
	if t.Status.ContainerStatus == nil || t.Status.ContainerStatus.ContainerID == "" {
		return "", nil
	}
	insp, err := c.ContainerInspect(ctx, t.Status.ContainerStatus.ContainerID)
	if err != nil {
		return "", err
	}
	if insp.State == nil || insp.State.Health == nil {
		return "", nil
	}
	return insp.State.Health.Status, nil
}

func allConverged(ss []domain.ServiceStatus) bool {
	if len(ss) == 0 {
		return false
	}
	for _, s := range ss {
		if s.RunningReplicas != s.DesiredReplicas {
			return false
		}
		if s.Health == "unhealthy" {
			return false
		}
	}
	return true
}

func envMapToSlice(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return out
}

func (c *Client) networkID(ctx context.Context, name string) (string, error) {
	n, err := c.NetworkInspect(ctx, name, network.InspectOptions{})
	if err != nil {
		return "", err
	}
	return n.ID, nil
}

func (c *Client) secretID(ctx context.Context, name string) (string, error) {
	s, _, err := c.SecretInspectWithRaw(ctx, name)
	if err != nil {
		return "", err
	}
	return s.ID, nil
}

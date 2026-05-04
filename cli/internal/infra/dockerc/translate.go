package dockerc

import (
	"context"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/swarm"
)

func fileMode(m uint32) os.FileMode { return os.FileMode(m) }

const StackLabel = "com.docker.stack.namespace"

// resolver looks up Swarm object IDs by name. *Client implements it via the
// SDK; tests inject a stub to avoid needing a live daemon.
type resolver interface {
	networkID(ctx context.Context, name string) (string, error)
	secretID(ctx context.Context, name string) (string, error)
}

func translateService(ctx context.Context, r resolver, stackName, name string, svc types.ServiceConfig) (swarm.ServiceSpec, error) {
	labels := mergeLabels(map[string]string(svc.Labels), map[string]string{StackLabel: stackName})

	spec := swarm.ServiceSpec{
		Annotations: swarm.Annotations{
			Name:   stackName + "_" + name,
			Labels: labels,
		},
		TaskTemplate: swarm.TaskSpec{
			ContainerSpec: &swarm.ContainerSpec{
				Image:   svc.Image,
				Command: []string(svc.Command),
				Args:    []string(svc.Entrypoint),
				Env:     envSlice(svc.Environment),
				Labels:  map[string]string{StackLabel: stackName},
			},
		},
	}

	if hc := translateHealthcheck(svc.HealthCheck); hc != nil {
		spec.TaskTemplate.ContainerSpec.Healthcheck = hc
	}

	if svc.Deploy != nil {
		applyDeploy(&spec, svc.Deploy)
	}

	if len(svc.Ports) > 0 {
		spec.EndpointSpec = &swarm.EndpointSpec{Ports: translatePorts(svc.Ports)}
	}

	netAttach, err := resolveNetworks(ctx, r, svc.Networks)
	if err != nil {
		return spec, fmt.Errorf("resolving networks for %s: %w", name, err)
	}
	spec.TaskTemplate.Networks = netAttach

	secRefs, err := resolveSecrets(ctx, r, svc.Secrets)
	if err != nil {
		return spec, fmt.Errorf("resolving secrets for %s: %w", name, err)
	}
	spec.TaskTemplate.ContainerSpec.Secrets = secRefs

	return spec, nil
}

func translateHealthcheck(h *types.HealthCheckConfig) *container.HealthConfig {
	if h == nil {
		return nil
	}
	hc := &container.HealthConfig{Test: []string(h.Test)}
	if h.Disable {
		hc.Test = []string{"NONE"}
	}
	if h.Timeout != nil {
		hc.Timeout = time.Duration(*h.Timeout)
	}
	if h.Interval != nil {
		hc.Interval = time.Duration(*h.Interval)
	}
	if h.StartPeriod != nil {
		hc.StartPeriod = time.Duration(*h.StartPeriod)
	}
	if h.StartInterval != nil {
		hc.StartInterval = time.Duration(*h.StartInterval)
	}
	if h.Retries != nil {
		hc.Retries = int(*h.Retries)
	}
	return hc
}

func applyDeploy(spec *swarm.ServiceSpec, d *types.DeployConfig) {
	if d.Replicas != nil {
		r := uint64(*d.Replicas)
		spec.Mode = swarm.ServiceMode{Replicated: &swarm.ReplicatedService{Replicas: &r}}
	}
	if len(d.Labels) > 0 {
		spec.Annotations.Labels = mergeLabels(spec.Annotations.Labels, map[string]string(d.Labels))
	}
	if d.RestartPolicy != nil {
		rp := &swarm.RestartPolicy{}
		if d.RestartPolicy.Condition != "" {
			rp.Condition = swarm.RestartPolicyCondition(d.RestartPolicy.Condition)
		}
		if d.RestartPolicy.MaxAttempts != nil {
			rp.MaxAttempts = d.RestartPolicy.MaxAttempts
		}
		if d.RestartPolicy.Delay != nil {
			delay := time.Duration(*d.RestartPolicy.Delay)
			rp.Delay = &delay
		}
		if d.RestartPolicy.Window != nil {
			win := time.Duration(*d.RestartPolicy.Window)
			rp.Window = &win
		}
		spec.TaskTemplate.RestartPolicy = rp
	}
	if d.UpdateConfig != nil {
		spec.UpdateConfig = translateUpdateConfig(d.UpdateConfig)
	}
	if d.RollbackConfig != nil {
		spec.RollbackConfig = translateUpdateConfig(d.RollbackConfig)
	}
}

func translateUpdateConfig(u *types.UpdateConfig) *swarm.UpdateConfig {
	out := &swarm.UpdateConfig{}
	if u.Parallelism != nil {
		out.Parallelism = *u.Parallelism
	}
	if u.Delay != 0 {
		out.Delay = time.Duration(u.Delay)
	}
	if u.FailureAction != "" {
		out.FailureAction = u.FailureAction
	}
	if u.Order != "" {
		out.Order = u.Order
	}
	return out
}

func translatePorts(ports []types.ServicePortConfig) []swarm.PortConfig {
	out := make([]swarm.PortConfig, 0, len(ports))
	for _, p := range ports {
		pc := swarm.PortConfig{
			Name:       p.Name,
			TargetPort: p.Target,
			Protocol:   swarm.PortConfigProtocol(p.Protocol),
		}
		if p.Mode != "" {
			pc.PublishMode = swarm.PortConfigPublishMode(p.Mode)
		}
		// Published is a string (may be a range like "8080-8090"); for the
		// single-port case we parse the leading uint32.
		var pub uint32
		_, _ = fmt.Sscanf(p.Published, "%d", &pub)
		pc.PublishedPort = pub
		out = append(out, pc)
	}
	return out
}

func resolveNetworks(ctx context.Context, r resolver, nets map[string]*types.ServiceNetworkConfig) ([]swarm.NetworkAttachmentConfig, error) {
	if len(nets) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(nets))
	for k := range nets {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make([]swarm.NetworkAttachmentConfig, 0, len(keys))
	for _, name := range keys {
		id, err := r.networkID(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("network %q: %w", name, err)
		}
		nc := swarm.NetworkAttachmentConfig{Target: id}
		if cfg := nets[name]; cfg != nil {
			nc.Aliases = cfg.Aliases
			if len(cfg.DriverOpts) > 0 {
				nc.DriverOpts = map[string]string(cfg.DriverOpts)
			}
		}
		out = append(out, nc)
	}
	return out, nil
}

func resolveSecrets(ctx context.Context, r resolver, secs []types.ServiceSecretConfig) ([]*swarm.SecretReference, error) {
	if len(secs) == 0 {
		return nil, nil
	}
	out := make([]*swarm.SecretReference, 0, len(secs))
	for _, s := range secs {
		id, err := r.secretID(ctx, s.Source)
		if err != nil {
			return nil, fmt.Errorf("secret %q: %w", s.Source, err)
		}
		target := s.Target
		if target == "" {
			target = s.Source
		}
		var mode uint32 = 0o444
		if s.Mode != nil {
			mode = uint32(*s.Mode)
		}
		out = append(out, &swarm.SecretReference{
			SecretID:   id,
			SecretName: s.Source,
			File: &swarm.SecretReferenceFileTarget{
				Name: target,
				UID:  s.UID,
				GID:  s.GID,
				Mode: fileMode(mode),
			},
		})
	}
	return out, nil
}

func envSlice(env types.MappingWithEquals) []string {
	if len(env) == 0 {
		return nil
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		v := env[k]
		if v == nil {
			out = append(out, k)
		} else {
			out = append(out, k+"="+*v)
		}
	}
	return out
}

func mergeLabels(base, overlay map[string]string) map[string]string {
	if len(base) == 0 && len(overlay) == 0 {
		return nil
	}
	out := make(map[string]string, len(base)+len(overlay))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range overlay {
		out[k] = v
	}
	return out
}

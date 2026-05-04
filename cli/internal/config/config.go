package config

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

type Config struct {
	AdvertiseAddr string `koanf:"advertise_addr"`
	CertDir       string `koanf:"cert_dir"`
	DefaultDomain string `koanf:"default_domain"`
	DockerSocket  string `koanf:"docker_socket"`
}

var defaults = map[string]any{
	"advertise_addr": "127.0.0.1",
	"cert_dir":       "/srv/certs",
	"default_domain": "localhost",
	"docker_socket":  "/var/run/docker.sock",
}

func Load(cfgPath string, flagOverrides map[string]any) (*koanf.Koanf, *Config, error) {
	k := koanf.New(".")

	if err := k.Load(confmap.Provider(defaults, "."), nil); err != nil {
		return nil, nil, err
	}

	if err := k.Load(file.Provider(cfgPath), yaml.Parser()); err != nil {
		var pathErr *fs.PathError
		if !errors.As(err, &pathErr) {
			return nil, nil, err
		}
	}

	envProvider := env.Provider(".", env.Opt{
		Prefix: "HM_",
		TransformFunc: func(key, value string) (string, any) {
			return strings.ToLower(strings.TrimPrefix(key, "HM_")), value
		},
	})
	if err := k.Load(envProvider, nil); err != nil {
		return nil, nil, err
	}

	if len(flagOverrides) > 0 {
		if err := k.Load(confmap.Provider(flagOverrides, "."), nil); err != nil {
			return nil, nil, err
		}
	}

	out := &Config{}
	if err := k.Unmarshal("", out); err != nil {
		return nil, nil, err
	}
	return k, out, nil
}

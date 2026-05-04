package config

import (
	"os"
	"path/filepath"
)

func ResolveConfigPath() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "hm", "config.yaml")
	}
	return filepath.Join(os.Getenv("HOME"), ".config", "hm", "config.yaml")
}

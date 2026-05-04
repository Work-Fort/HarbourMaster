package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadPrecedence(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	body := "advertise_addr: file_value\ncert_dir: /a\n"
	if err := os.WriteFile(cfgFile, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HM_CERT_DIR", "/b")

	_, cfg, err := Load(cfgFile, map[string]any{"cert_dir": "/c"})
	if err != nil {
		t.Fatal(err)
	}

	if cfg.AdvertiseAddr != "file_value" {
		t.Errorf("AdvertiseAddr from file: got %q", cfg.AdvertiseAddr)
	}
	if cfg.CertDir != "/c" {
		t.Errorf("CertDir flag should win: got %q", cfg.CertDir)
	}
}

func TestLoadDefaults(t *testing.T) {
	_, cfg, err := Load("/nonexistent/path/config.yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AdvertiseAddr != "127.0.0.1" {
		t.Errorf("default AdvertiseAddr: got %q", cfg.AdvertiseAddr)
	}
	if cfg.CertDir != "/srv/certs" {
		t.Errorf("default CertDir: got %q", cfg.CertDir)
	}
	if cfg.DefaultDomain != "localhost" {
		t.Errorf("default DefaultDomain: got %q", cfg.DefaultDomain)
	}
	if cfg.DockerSocket != "/var/run/docker.sock" {
		t.Errorf("default DockerSocket: got %q", cfg.DockerSocket)
	}
}

func TestLoadEnvOverridesFile(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgFile, []byte("cert_dir: /from_file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HM_CERT_DIR", "/from_env")
	_, cfg, err := Load(cfgFile, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CertDir != "/from_env" {
		t.Errorf("env should override file: got %q", cfg.CertDir)
	}
}

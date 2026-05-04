package config

import (
	"path/filepath"
	"testing"
)

func TestResolveConfigPath(t *testing.T) {
	tests := []struct {
		name       string
		xdgHome    string
		homeDir    string
		wantSuffix string
	}{
		{"xdg_set", "/x/cfg", "/h", filepath.Join("/x/cfg", "hm", "config.yaml")},
		{"xdg_unset", "", "/h", filepath.Join("/h", ".config", "hm", "config.yaml")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", tc.xdgHome)
			t.Setenv("HOME", tc.homeDir)
			got := ResolveConfigPath()
			if got != tc.wantSuffix {
				t.Fatalf("got %q, want %q", got, tc.wantSuffix)
			}
		})
	}
}

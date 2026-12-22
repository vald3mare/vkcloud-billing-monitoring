package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProtectedServerAndDefaultDryRun(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		valid        bool
	}{
		{"protected", `{"instances":{"enabled":true,"management_id":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa","server_ids":["AAAAAAAA-AAAA-AAAA-AAAA-AAAAAAAAAAAA"]}}`, false},
		{"safe", `{"instances":{"enabled":true,"management_id":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa","server_ids":["bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"]}}`, true},
		{"unknown field", `{"instances":{"enabled":true,"dryrun":false}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tc.config), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			if (err == nil) != tc.valid {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.valid && !cfg.Instances.DryRun {
				t.Fatal("dry-run must default to true")
			}
		})
	}
}

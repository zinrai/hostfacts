package main

import (
	"os"
	"path/filepath"
	"testing"
)

// writeTree creates files under root; keys are paths relative to root.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// linkTree creates symlinks under root, as sysfs links class entries to
// the device tree; keys are link paths, values targets, both relative to
// root.
func linkTree(t *testing.T, root string, links map[string]string) {
	t.Helper()
	for rel, target := range links {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(root, target), p); err != nil {
			t.Fatal(err)
		}
	}
}

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOutputIsReadableByOwnerAndGroupOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hostfacts.jsonl")

	if err := writeOutput(path, []byte("this run\n")); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, want -rw-r-----", info.Mode().Perm())
	}
}

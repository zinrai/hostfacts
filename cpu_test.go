package main

import (
	"strings"
	"testing"
)

func TestCPUWithoutTopologyStopsTheRun(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"proc/cpuinfo": "processor\t: 0\n"})

	err := collectCPU(root, &facts{})

	if err == nil || !strings.Contains(err.Error(), "no CPU topology") {
		t.Errorf("err = %v, want one saying no CPU topology was found", err)
	}
}

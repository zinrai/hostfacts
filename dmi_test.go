package main

import (
	"strings"
	"testing"
)

func TestMissingDMIStopsTheRun(t *testing.T) {
	err := collectDMI(t.TempDir(), &facts{})

	if err == nil || !strings.Contains(err.Error(), "sys/class/dmi/id is missing") {
		t.Errorf("err = %v, want one naming the missing sys/class/dmi/id", err)
	}
}

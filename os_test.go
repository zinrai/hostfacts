package main

import (
	"strings"
	"testing"
)

func TestOSReleaseValuesLoseTheirShellQuoting(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"etc/os-release": "ID=debian\nVERSION_ID='13'\nPRETTY_NAME=\"Price \\$5 \\\"quoted\\\"\"\n",
	})

	release, err := readOSRelease(root)
	if err != nil {
		t.Fatal(err)
	}
	if release["ID"] != "debian" || release["VERSION_ID"] != "13" || release["PRETTY_NAME"] != `Price $5 "quoted"` {
		t.Errorf("os-release = %q", release)
	}
}

func TestEmptyHostnameStopsTheRun(t *testing.T) {
	root := bareHost(t)
	writeTree(t, root, map[string]string{"proc/sys/kernel/hostname": "\n"})

	err := collectOS(root, &facts{})

	if err == nil || !strings.Contains(err.Error(), "hostname is empty") {
		t.Errorf("err = %v, want one saying the hostname is empty", err)
	}
}

// "uninitialized" is what systemd leaves in the file until first boot ends.
func TestMachineIDThatIsNotOneStopsTheRun(t *testing.T) {
	root := bareHost(t)
	writeTree(t, root, map[string]string{"etc/machine-id": "uninitialized\n"})

	err := collectOS(root, &facts{})

	if err == nil || !strings.Contains(err.Error(), "etc/machine-id does not hold a machine ID") {
		t.Errorf("err = %v, want one naming etc/machine-id", err)
	}
}

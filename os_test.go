package main

import "testing"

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

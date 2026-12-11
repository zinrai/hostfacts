package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"github.com/zinrai/facts-record"
)

type osFacts struct {
	// Hostname and MachineID are printed on every record as host and
	// machine_id, not inside the data of os.
	Hostname      string `json:"-"`
	MachineID     string `json:"-"`
	KernelRelease string `json:"kernel_release,omitempty"`
	KernelVersion string `json:"kernel_version,omitempty"`
	ID            string `json:"id,omitempty"`
	VersionID     string `json:"version_id,omitempty"`
	PrettyName    string `json:"pretty_name,omitempty"`
}

// collectOS reads /proc/sys/kernel, not uname(2): the same files are
// reachable under a fixture root in tests.
func collectOS(root string, f *facts) error {
	kernel := filepath.Join(root, "proc/sys/kernel")
	release, err := readOSRelease(root)
	if err != nil {
		return err
	}
	hostname, machineID, err := record.ReadIdentity(root)
	if err != nil {
		return err
	}
	f.OS = &osFacts{
		Hostname:      hostname,
		MachineID:     machineID,
		KernelRelease: readAttr(filepath.Join(kernel, "osrelease")),
		KernelVersion: readAttr(filepath.Join(kernel, "version")),
		ID:            release["ID"],
		VersionID:     release["VERSION_ID"],
		PrettyName:    release["PRETTY_NAME"],
	}
	return nil
}

// readOSRelease follows os-release(5): /etc first, /usr/lib as fallback.
func readOSRelease(root string) (map[string]string, error) {
	f, err := os.Open(filepath.Join(root, "etc/os-release"))
	if err != nil {
		f, err = os.Open(filepath.Join(root, "usr/lib/os-release"))
	}
	if err != nil {
		return map[string]string{}, nil
	}
	defer f.Close()

	values := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok || strings.HasPrefix(k, "#") {
			continue
		}
		values[k] = unquote(v)
	}
	return values, sc.Err()
}

var osReleaseEscapes = strings.NewReplacer(`\\`, `\`, `\"`, `"`, `\$`, `$`, "\\`", "`")

// unquote follows os-release(5): shell quoting, where only double quotes
// take backslash escapes. Not strconv.Unquote: it rejects \$ and \`.
func unquote(v string) string {
	if len(v) < 2 || v[0] != v[len(v)-1] {
		return v
	}
	switch v[0] {
	case '\'':
		return v[1 : len(v)-1]
	case '"':
		return osReleaseEscapes.Replace(v[1 : len(v)-1])
	}
	return v
}

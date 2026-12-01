package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type cpuFacts struct {
	LogicalCPUs int          `json:"logical_cpus"`
	Packages    []cpuPackage `json:"packages"`
}

type cpuPackage struct {
	ID        int64  `json:"id"`
	Vendor    string `json:"vendor,omitempty"`
	Model     string `json:"model,omitempty"`
	Microcode string `json:"microcode,omitempty"`
	Cores     int    `json:"cores"`
	Threads   int    `json:"threads"`
	coreKeys  map[string]bool
}

// collectCPU takes topology from sysfs, not /proc/cpuinfo: cpuinfo tells
// cores apart only by "core id", which repeats across dies of one package.
func collectCPU(root string, f *facts) error {
	info, err := readCPUInfo(filepath.Join(root, "proc/cpuinfo"))
	if err != nil {
		return err
	}
	base := filepath.Join(root, "sys/devices/system/cpu")
	names, err := listDir(base)
	if err != nil {
		return err
	}

	cpu := &cpuFacts{Packages: []cpuPackage{}}
	packages := map[int64]*cpuPackage{}
	for _, name := range names {
		num, err := strconv.Atoi(strings.TrimPrefix(name, "cpu"))
		if !strings.HasPrefix(name, "cpu") || err != nil {
			continue
		}
		topo := filepath.Join(base, name, "topology")
		pkgID := readInt(filepath.Join(topo, "physical_package_id"))
		// Offline CPUs have no topology directory.
		if pkgID == nil {
			continue
		}
		cpu.LogicalCPUs++
		p := packageFor(packages, *pkgID, info[num])
		p.Threads++
		// Siblings list, not core_id: core_id repeats across dies of one
		// package, while the siblings list names a physical core uniquely.
		p.coreKeys[readAttr(filepath.Join(topo, "thread_siblings_list"))] = true
	}

	// Stop, not zero: a host without a CPU does not exist, so no package
	// means the topology was unreadable.
	if len(packages) == 0 {
		return fmt.Errorf("no CPU topology under %s", base)
	}
	for _, p := range packages {
		p.Cores = len(p.coreKeys)
		cpu.Packages = append(cpu.Packages, *p)
	}
	slices.SortFunc(cpu.Packages, func(a, b cpuPackage) int { return int(a.ID - b.ID) })
	f.CPU = cpu
	return nil
}

func packageFor(packages map[int64]*cpuPackage, id int64, info map[string]string) *cpuPackage {
	if p, ok := packages[id]; ok {
		return p
	}
	p := &cpuPackage{
		ID:        id,
		Vendor:    info["vendor_id"],
		Model:     info["model name"],
		Microcode: info["microcode"],
		coreKeys:  map[string]bool{},
	}
	packages[id] = p
	return p
}

func readCPUInfo(path string) (map[int]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	entries := map[int]map[string]string{}
	current := -1
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if k == "processor" {
			current, _ = strconv.Atoi(v)
			entries[current] = map[string]string{}
			continue
		}
		if entries[current] != nil {
			entries[current][k] = v
		}
	}
	return entries, sc.Err()
}

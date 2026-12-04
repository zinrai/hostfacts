package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// facts holds one field per collector. Every field is set after a
// successful run.
type facts struct {
	OS     *osFacts
	DMI    *dmiFacts
	CPU    *cpuFacts
	Memory *memoryFacts
	PCI    *pciFacts
	Block  *blockFacts
	Net    *netFacts
}

// A collector fills its own field of facts and no other, so collectors can
// run concurrently on one facts; data returns that field for the record.
// perHost names the properties of its data that tell one piece of
// hardware, or one host, from another of the same make.
type collector struct {
	name    string
	version int
	perHost []string
	collect func(root string, f *facts) error
	data    func(f *facts) any
}

var coreCollectors = []collector{
	{"os", 1, nil, collectOS, func(f *facts) any { return f.OS }},
	{"dmi", 1, []string{"serial", "uuid"}, collectDMI, func(f *facts) any { return f.DMI }},
	{"cpu", 1, nil, collectCPU, func(f *facts) any { return f.CPU }},
	{"memory", 1, []string{"serial", "asset_tag"}, collectMemory, func(f *facts) any { return f.Memory }},
	{"pci", 1, nil, collectPCI, func(f *facts) any { return f.PCI }},
	{"block", 1, []string{"serial", "wwid"}, collectBlock, func(f *facts) any { return f.Block }},
	{"net", 1, []string{"mac_address", "permanent_mac_address", "address"}, collectNet, func(f *facts) any { return f.Net }},
}

// collect returns one record per collector, always all of them: a kind that
// is present with an empty list says "collected, none found", which a
// missing line could not.
func collect(version, root string, timeout time.Duration) ([]record, error) {
	f, err := collectFacts(coreCollectors, root, timeout)
	if err != nil {
		return nil, err
	}
	// One timestamp for the run, so its records can be matched up again.
	now := time.Now().UTC().Format(time.RFC3339)
	records := make([]record, 0, len(coreCollectors))
	for _, c := range coreCollectors {
		records = append(records, record{
			Kind:            c.name,
			KindVersion:     c.version,
			Host:            f.OS.Hostname,
			MachineID:       f.OS.MachineID,
			GeneratedAt:     now,
			Producer:        "hostfacts",
			ProducerVersion: version,
			PerHost:         c.perHost,
			Data:            c.data(f),
		})
	}
	return records, nil
}

type result struct {
	name string
	err  error
}

// collectFacts runs every collector concurrently so that one blocked sysfs
// read is reported by name instead of hanging the whole run.
func collectFacts(collectors []collector, root string, timeout time.Duration) (*facts, error) {
	f := &facts{}
	results := make(chan result, len(collectors))
	pending := map[string]bool{}
	for _, c := range collectors {
		pending[c.name] = true
		go runCollector(c, root, f, results)
	}

	deadline := time.After(timeout)
	for range collectors {
		r, ok := waitResult(results, deadline)
		if !ok {
			return nil, fmt.Errorf("collectors did not finish within %s: %s", timeout, pendingNames(pending))
		}
		if r.err != nil {
			return nil, fmt.Errorf("%s: %w", r.name, r.err)
		}
		delete(pending, r.name)
	}
	return f, nil
}

func runCollector(c collector, root string, f *facts, results chan<- result) {
	results <- result{name: c.name, err: c.collect(root, f)}
}

func waitResult(results <-chan result, deadline <-chan time.Time) (result, bool) {
	select {
	case r := <-results:
		return r, true
	case <-deadline:
		return result{}, false
	}
}

func pendingNames(pending map[string]bool) string {
	var names []string
	for n := range pending {
		names = append(names, n)
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

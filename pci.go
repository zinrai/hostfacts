package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// pciFacts wraps the list in an object, as every kind's data is one, so that
// properties can be added beside the list later.
type pciFacts struct {
	Devices []pciDevice `json:"devices"`
}

type pciDevice struct {
	Address         string                      `json:"address"`
	Vendor          string                      `json:"vendor"`
	Device          string                      `json:"device"`
	SubsystemVendor string                      `json:"subsystem_vendor,omitempty"`
	SubsystemDevice string                      `json:"subsystem_device,omitempty"`
	Class           string                      `json:"class"`
	Revision        string                      `json:"revision,omitempty"`
	Driver          string                      `json:"driver,omitempty"`
	Slot            string                      `json:"slot,omitempty"`
	NUMANode        *int64                      `json:"numa_node,omitempty"`
	LinkSpeed       string                      `json:"link_speed,omitempty"`
	LinkWidth       *int64                      `json:"link_width,omitempty"`
	MaxLinkSpeed    string                      `json:"max_link_speed,omitempty"`
	MaxLinkWidth    *int64                      `json:"max_link_width,omitempty"`
	AER             map[string]map[string]int64 `json:"aer,omitempty"`
}

var aerFiles = map[string]string{
	"correctable": "aer_dev_correctable",
	"nonfatal":    "aer_dev_nonfatal",
	"fatal":       "aer_dev_fatal",
}

// collectPCI reports numeric IDs, not names: names need pci.ids, a file the
// host may not have, and the consumer can map IDs with its own copy.
func collectPCI(root string, f *facts) error {
	base := filepath.Join(root, "sys/bus/pci/devices")
	names, err := listDir(base)
	if err != nil {
		return err
	}
	slots, err := readPCISlots(filepath.Join(root, "sys/bus/pci/slots"))
	if err != nil {
		return err
	}

	devices := []pciDevice{}
	for _, addr := range names {
		d := filepath.Join(base, addr)
		dev := pciDevice{
			Address:         addr,
			Vendor:          readAttr(filepath.Join(d, "vendor")),
			Device:          readAttr(filepath.Join(d, "device")),
			SubsystemVendor: readAttr(filepath.Join(d, "subsystem_vendor")),
			SubsystemDevice: readAttr(filepath.Join(d, "subsystem_device")),
			Class:           readAttr(filepath.Join(d, "class")),
			Revision:        readAttr(filepath.Join(d, "revision")),
			Driver:          linkBase(filepath.Join(d, "driver")),
			Slot:            slots[slotAddress(addr)],
			NUMANode:        readInt(filepath.Join(d, "numa_node")),
			LinkSpeed:       readAttr(filepath.Join(d, "current_link_speed")),
			LinkWidth:       readInt(filepath.Join(d, "current_link_width")),
			MaxLinkSpeed:    readAttr(filepath.Join(d, "max_link_speed")),
			MaxLinkWidth:    readInt(filepath.Join(d, "max_link_width")),
			AER:             readAER(d),
		}
		devices = append(devices, dev)
	}
	f.PCI = &pciFacts{Devices: devices}
	return nil
}

// slotAddress drops the function number: a slot covers every function of
// the device in it ("0000:3b:00.1" sits in the slot at "0000:3b:00").
func slotAddress(addr string) string {
	dev, _, _ := strings.Cut(addr, ".")
	return dev
}

func readPCISlots(base string) (map[string]string, error) {
	names, err := listDir(base)
	if err != nil {
		return nil, err
	}
	slots := map[string]string{}
	for _, name := range names {
		addr := readAttr(filepath.Join(base, name, "address"))
		if addr != "" {
			slots[addr] = name
		}
	}
	return slots, nil
}

func readAER(dir string) map[string]map[string]int64 {
	aer := map[string]map[string]int64{}
	for key, file := range aerFiles {
		counters := readCounters(filepath.Join(dir, file))
		if counters != nil {
			aer[key] = counters
		}
	}
	if len(aer) == 0 {
		return nil
	}
	return aer
}

// readCounters parses "<name> <count>" lines, the format of the PCIe AER
// statistics in sysfs.
func readCounters(path string) map[string]int64 {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	counters := map[string]int64{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 2 {
			continue
		}
		if v, err := strconv.ParseInt(fields[1], 10, 64); err == nil {
			counters[fields[0]] = v
		}
	}
	if sc.Err() != nil {
		return nil
	}
	return counters
}

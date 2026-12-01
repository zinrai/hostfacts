package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type blockFacts struct {
	Devices []blockDevice `json:"devices"`
}

type blockDevice struct {
	Name              string   `json:"name"`
	SizeBytes         *int64   `json:"size_bytes,omitempty"`
	Rotational        *bool    `json:"rotational,omitempty"`
	Removable         *bool    `json:"removable,omitempty"`
	LogicalBlockSize  *int64   `json:"logical_block_size,omitempty"`
	PhysicalBlockSize *int64   `json:"physical_block_size,omitempty"`
	Vendor            string   `json:"vendor,omitempty"`
	Model             string   `json:"model,omitempty"`
	Serial            string   `json:"serial,omitempty"`
	Firmware          string   `json:"firmware,omitempty"`
	WWID              string   `json:"wwid,omitempty"`
	PCIAddresses      []string `json:"pci_addresses,omitempty"`
}

// collectBlock reports whole disks that have a parent device. loop, dm, md
// and nbd have none, and are OS configuration, not hardware.
func collectBlock(root string, f *facts) error {
	base := filepath.Join(root, "sys/class/block")
	names, err := listDir(base)
	if err != nil {
		return err
	}

	devices := []blockDevice{}
	for _, name := range names {
		dev := realDevice(filepath.Join(base, name))
		chain := ancestors(dev)
		// DEVTYPE, not the layout: disks and partitions sit side by side in
		// /sys/class/block. hidden marks the per-path devices under an NVMe
		// multipath head (nvme0c0n1), which repeat the head (nvme0n1).
		if len(chain) == 0 || ueventValue(dev, "DEVTYPE") != "disk" || readAttr(filepath.Join(dev, "hidden")) == "1" {
			continue
		}
		devices = append(devices, readBlockDevice(dev, chain))
	}
	f.Block = &blockFacts{Devices: devices}
	return nil
}

// readBlockDevice reads identity from the parent device that owns it, found
// by subsystem: the SCSI device, or the NVMe controller or subsystem.
func readBlockDevice(dev string, chain []sysDevice) blockDevice {
	d := blockDevice{
		Name:       filepath.Base(dev),
		Rotational: readBool(filepath.Join(dev, "queue/rotational")),
		// Optical drives and BMC virtual media are "disks" to the kernel;
		// removable lets the consumer tell them from fixed disks.
		Removable:         readBool(filepath.Join(dev, "removable")),
		LogicalBlockSize:  readInt(filepath.Join(dev, "queue/logical_block_size")),
		PhysicalBlockSize: readInt(filepath.Join(dev, "queue/physical_block_size")),
		// virtio-blk exports serial, and NVMe wwid, on the disk itself.
		Serial:       readAttr(filepath.Join(dev, "serial")),
		WWID:         readAttr(filepath.Join(dev, "wwid")),
		PCIAddresses: blockPCIAddresses(chain),
	}
	// size is in 512-byte sectors regardless of the logical block size.
	if sectors := readInt(filepath.Join(dev, "size")); sectors != nil {
		bytes := *sectors * 512
		d.SizeBytes = &bytes
	}
	if scsi := nearest(chain, "scsi"); scsi != "" {
		d.Vendor = readAttr(filepath.Join(scsi, "vendor"))
		d.Model = readAttr(filepath.Join(scsi, "model"))
		d.Firmware = readAttr(filepath.Join(scsi, "rev"))
		d.WWID = readAttr(filepath.Join(scsi, "wwid"))
		d.Serial = readVPDSerial(filepath.Join(scsi, "vpd_pg80"))
	}
	// With NVMe multipath the disk hangs under the subsystem, without it
	// under the controller. Both carry the same three attributes.
	if nvme := firstNonEmpty(nearest(chain, "nvme"), nearest(chain, "nvme-subsystem")); nvme != "" {
		d.Model = readAttr(filepath.Join(nvme, "model"))
		d.Serial = readAttr(filepath.Join(nvme, "serial"))
		d.Firmware = readAttr(filepath.Join(nvme, "firmware_rev"))
	}
	return d
}

var nvmeControllerPattern = regexp.MustCompile(`^nvme[0-9]+$`)

// A list, not one address: an NVMe multipath head has no PCI ancestor, only
// links from its subsystem to one controller per path.
func blockPCIAddresses(chain []sysDevice) []string {
	if addr := pciAddress(chain); addr != "" {
		return []string{addr}
	}
	subsystem := nearest(chain, "nvme-subsystem")
	if subsystem == "" {
		return nil
	}
	names, _ := listDir(subsystem)
	var addrs []string
	for _, name := range names {
		if !nvmeControllerPattern.MatchString(name) {
			continue
		}
		controller := realDevice(filepath.Join(subsystem, name))
		if addr := pciAddress(ancestors(controller)); addr != "" {
			addrs = append(addrs, addr)
		}
	}
	slices.Sort(addrs)
	return slices.Compact(addrs)
}

// readVPDSerial decodes the Unit Serial Number VPD page (SPC-4, 7.8.15):
// a 4-byte header whose last two bytes give the length of the serial.
func readVPDSerial(path string) string {
	page, err := os.ReadFile(path)
	if err != nil || len(page) < 4 || page[1] != 0x80 {
		return ""
	}
	n := int(page[2])<<8 | int(page[3])
	if 4+n > len(page) {
		return ""
	}
	return strings.TrimSpace(string(page[4 : 4+n]))
}

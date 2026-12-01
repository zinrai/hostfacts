package main

import (
	"slices"
	"testing"
)

const (
	pciNVMe0 = "sys/devices/pci0000:00/0000:00:1d.0/0000:3b:00.0"
	pciNVMe1 = "sys/devices/pci0000:00/0000:00:1d.4/0000:3c:00.0"
	subsys0  = "sys/devices/virtual/nvme-subsystem/nvme-subsys0"
)

func TestNVMeDiskUnderItsControllerReportsThatPCIFunction(t *testing.T) {
	root := t.TempDir()
	controller := pciNVMe0 + "/nvme/nvme0"
	writeTree(t, root, map[string]string{
		controller + "/serial":                   "90LS1005T51M\n",
		controller + "/nvme0n1/uevent":           "DEVTYPE=disk\n",
		controller + "/nvme0n1/nvme0n1p1/uevent": "DEVTYPE=partition\n",
	})
	linkTree(t, root, map[string]string{
		pciNVMe0 + "/subsystem":                     "sys/bus/pci",
		controller + "/subsystem":                   "sys/class/nvme",
		controller + "/nvme0n1/subsystem":           "sys/class/block",
		controller + "/nvme0n1/nvme0n1p1/subsystem": "sys/class/block",
		"sys/class/block/nvme0n1":                   controller + "/nvme0n1",
		"sys/class/block/nvme0n1p1":                 controller + "/nvme0n1/nvme0n1p1",
	})

	disks := mustCollectBlock(t, root)

	if len(disks) != 1 || disks[0].Name != "nvme0n1" {
		t.Fatalf("disks = %+v, want nvme0n1 alone, without its partition", disks)
	}
	if disks[0].Serial != "90LS1005T51M" || !slices.Equal(disks[0].PCIAddresses, []string{"0000:3b:00.0"}) {
		t.Errorf("nvme0n1 = %+v, want serial 90LS1005T51M at 0000:3b:00.0", disks[0])
	}
}

// With NVMe multipath, the layout of stock distribution kernels, the disk
// hangs under a virtual subsystem and only links lead to its controllers.
func TestNVMeMultipathHeadReportsEveryControllerOfItsSubsystem(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		subsys0 + "/serial":                       "90LS1005T51M\n",
		subsys0 + "/nvme0n1/uevent":               "DEVTYPE=disk\n",
		subsys0 + "/nvme0n1/hidden":               "0\n",
		pciNVMe0 + "/nvme/nvme0/nvme0c0n1/uevent": "DEVTYPE=disk\n",
		pciNVMe0 + "/nvme/nvme0/nvme0c0n1/hidden": "1\n",
		pciNVMe1 + "/nvme/nvme1/nvme0c1n1/uevent": "DEVTYPE=disk\n",
		pciNVMe1 + "/nvme/nvme1/nvme0c1n1/hidden": "1\n",
	})
	linkTree(t, root, map[string]string{
		pciNVMe0 + "/subsystem":                      "sys/bus/pci",
		pciNVMe1 + "/subsystem":                      "sys/bus/pci",
		pciNVMe0 + "/nvme/nvme0/subsystem":           "sys/class/nvme",
		pciNVMe1 + "/nvme/nvme1/subsystem":           "sys/class/nvme",
		pciNVMe0 + "/nvme/nvme0/nvme0c0n1/subsystem": "sys/class/block",
		pciNVMe1 + "/nvme/nvme1/nvme0c1n1/subsystem": "sys/class/block",
		subsys0 + "/subsystem":                       "sys/class/nvme-subsystem",
		subsys0 + "/nvme0":                           pciNVMe0 + "/nvme/nvme0",
		subsys0 + "/nvme1":                           pciNVMe1 + "/nvme/nvme1",
		subsys0 + "/nvme0n1/subsystem":               "sys/class/block",
		"sys/class/block/nvme0n1":                    subsys0 + "/nvme0n1",
		"sys/class/block/nvme0c0n1":                  pciNVMe0 + "/nvme/nvme0/nvme0c0n1",
		"sys/class/block/nvme0c1n1":                  pciNVMe1 + "/nvme/nvme1/nvme0c1n1",
	})

	disks := mustCollectBlock(t, root)

	if len(disks) != 1 || disks[0].Name != "nvme0n1" {
		t.Fatalf("disks = %+v, want the head nvme0n1 alone, without its per-path devices", disks)
	}
	want := []string{"0000:3b:00.0", "0000:3c:00.0"}
	if disks[0].Serial != "90LS1005T51M" || !slices.Equal(disks[0].PCIAddresses, want) {
		t.Errorf("nvme0n1 = %+v, want serial 90LS1005T51M at %v", disks[0], want)
	}
}

func TestDiskWithoutParentDeviceIsSkipped(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"sys/devices/virtual/block/loop0/uevent": "DEVTYPE=disk\n"})
	linkTree(t, root, map[string]string{
		"sys/devices/virtual/block/loop0/subsystem": "sys/class/block",
		"sys/class/block/loop0":                     "sys/devices/virtual/block/loop0",
	})

	if disks := mustCollectBlock(t, root); len(disks) != 0 {
		t.Errorf("disks = %+v, want none", disks)
	}
}

func mustCollectBlock(t *testing.T, root string) []blockDevice {
	t.Helper()
	f := &facts{}
	if err := collectBlock(root, f); err != nil {
		t.Fatal(err)
	}
	return f.Block.Devices
}

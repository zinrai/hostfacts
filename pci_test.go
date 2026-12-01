package main

import "testing"

const pciFunction = "sys/devices/pci0000:3a/0000:3b:00.1"

func TestPCIDeviceReportsAERCountersAndSlot(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		pciFunction + "/aer_dev_correctable": "RxErr 0\nBadTLP 3\nTOTAL_ERR_COR 3\n",
		"sys/bus/pci/slots/7/address":        "0000:3b:00\n",
	})

	d := mustCollectOnePCI(t, root)

	if d.AER["correctable"]["BadTLP"] != 3 || d.Slot != "7" {
		t.Errorf("device = %+v, want BadTLP 3 in slot 7", d)
	}
}

func TestPCIValuesArePrintedAsTheKernelPrintsThem(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		pciFunction + "/numa_node":          "-1\n",
		pciFunction + "/current_link_speed": "Unknown\n",
		pciFunction + "/current_link_width": "0\n",
		pciFunction + "/max_link_width":     "255\n",
	})

	d := mustCollectOnePCI(t, root)

	if d.NUMANode == nil || *d.NUMANode != -1 || d.LinkSpeed != "Unknown" {
		t.Errorf("device = %+v, want numa_node -1 and link_speed Unknown", d)
	}
	if d.LinkWidth == nil || *d.LinkWidth != 0 || d.MaxLinkWidth == nil || *d.MaxLinkWidth != 255 {
		t.Errorf("device = %+v, want link_width 0 and max_link_width 255", d)
	}
}

// mustCollectOnePCI links pciFunction into /sys/bus/pci/devices and returns
// what collectPCI reports for it.
func mustCollectOnePCI(t *testing.T, root string) pciDevice {
	t.Helper()
	writeTree(t, root, map[string]string{pciFunction + "/vendor": "0x15b3\n"})
	linkTree(t, root, map[string]string{"sys/bus/pci/devices/0000:3b:00.1": pciFunction})
	f := &facts{}
	if err := collectPCI(root, f); err != nil {
		t.Fatal(err)
	}
	return f.PCI.Devices[0]
}

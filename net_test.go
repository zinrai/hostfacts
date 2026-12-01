package main

import "testing"

const (
	pciNIC  = "sys/devices/pci0000:00/0000:00:1c.0/0000:5e:00.0"
	netBond = "sys/devices/virtual/net/bond0"
)

func TestBondSlaveKeepsItsPermanentMACAndTheBondIsSkipped(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		pciNIC + "/net/eth0/address":                   "3c:fd:fe:00:00:aa\n",
		pciNIC + "/net/eth0/bonding_slave/perm_hwaddr": "3c:fd:fe:00:00:01\n",
		netBond + "/address":                           "3c:fd:fe:00:00:aa\n",
	})
	linkTree(t, root, map[string]string{
		pciNIC + "/subsystem":          "sys/bus/pci",
		pciNIC + "/net/eth0/subsystem": "sys/class/net",
		pciNIC + "/net/eth0/master":    netBond,
		netBond + "/subsystem":         "sys/class/net",
		"sys/class/net/eth0":           pciNIC + "/net/eth0",
		"sys/class/net/bond0":          netBond,
	})

	nics := mustCollectNet(t, root)

	if len(nics) != 1 || nics[0].Name != "eth0" {
		t.Fatalf("interfaces = %+v, want eth0 alone", nics)
	}
	if nics[0].PermanentMACAddress != "3c:fd:fe:00:00:01" || nics[0].Master != "bond0" {
		t.Errorf("eth0 = %+v, want permanent MAC 3c:fd:fe:00:00:01 under bond0", nics[0])
	}
}

func TestInterfaceDriverIsThatOfItsParentDevice(t *testing.T) {
	root := t.TempDir()
	pci := "sys/devices/pci0000:00/0000:00:03.0"
	writeTree(t, root, map[string]string{pci + "/virtio0/net/eth0/address": "52:54:00:34:54:d9\n"})
	linkTree(t, root, map[string]string{
		pci + "/subsystem":                  "sys/bus/pci",
		pci + "/driver":                     "sys/bus/pci/drivers/virtio-pci",
		pci + "/virtio0/subsystem":          "sys/bus/virtio",
		pci + "/virtio0/driver":             "sys/bus/virtio/drivers/virtio_net",
		pci + "/virtio0/net/eth0/subsystem": "sys/class/net",
		"sys/class/net/eth0":                pci + "/virtio0/net/eth0",
	})

	nics := mustCollectNet(t, root)

	if len(nics) != 1 || nics[0].Driver != "virtio_net" || nics[0].PCIAddress != "0000:00:03.0" {
		t.Errorf("interfaces = %+v, want eth0 driven by virtio_net at 0000:00:03.0", nics)
	}
}

func TestInterfaceValuesArePrintedAsTheKernelPrintsThem(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		pciNIC + "/net/eth0/speed":  "-1\n",
		pciNIC + "/net/eth0/duplex": "unknown\n",
	})
	linkTree(t, root, map[string]string{
		pciNIC + "/subsystem":          "sys/bus/pci",
		pciNIC + "/net/eth0/subsystem": "sys/class/net",
		"sys/class/net/eth0":           pciNIC + "/net/eth0",
	})

	nics := mustCollectNet(t, root)

	if len(nics) != 1 || nics[0].SpeedMbps == nil || *nics[0].SpeedMbps != -1 || nics[0].Duplex != "unknown" {
		t.Errorf("interfaces = %+v, want eth0 with speed -1 and duplex unknown", nics)
	}
}

func mustCollectNet(t *testing.T, root string) []netInterface {
	t.Helper()
	f := &facts{}
	if err := collectNet(root, f); err != nil {
		t.Fatal(err)
	}
	return f.Net.Interfaces
}

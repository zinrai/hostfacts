package main

import "path/filepath"

type netFacts struct {
	Interfaces []netInterface `json:"interfaces"`
	Addresses  []netAddress   `json:"addresses"`
}

type netInterface struct {
	Name                string `json:"name"`
	MACAddress          string `json:"mac_address,omitempty"`
	PermanentMACAddress string `json:"permanent_mac_address,omitempty"`
	MTU                 *int64 `json:"mtu,omitempty"`
	OperState           string `json:"oper_state,omitempty"`
	SpeedMbps           *int64 `json:"speed_mbps,omitempty"`
	Duplex              string `json:"duplex,omitempty"`
	Driver              string `json:"driver,omitempty"`
	PCIAddress          string `json:"pci_address,omitempty"`
	Master              string `json:"master,omitempty"`
}

// collectNet reports interfaces that have a parent device. Bonds, bridges,
// VLANs and veth have none, and are OS configuration, not hardware.
func collectNet(root string, f *facts) error {
	base := filepath.Join(root, "sys/class/net")
	names, err := listDir(base)
	if err != nil {
		return err
	}

	interfaces := []netInterface{}
	for _, name := range names {
		dev := realDevice(filepath.Join(base, name))
		chain := ancestors(dev)
		if len(chain) == 0 {
			continue
		}
		interfaces = append(interfaces, readNetInterface(dev, chain))
	}
	addresses, err := readAddresses(root)
	if err != nil {
		return err
	}
	f.Net = &netFacts{Interfaces: interfaces, Addresses: addresses}
	return nil
}

func readNetInterface(dev string, chain []sysDevice) netInterface {
	return netInterface{
		Name:       filepath.Base(dev),
		MACAddress: readAttr(filepath.Join(dev, "address")),
		// A bond overwrites address on its slaves; this keeps the address
		// that identifies the NIC.
		PermanentMACAddress: readAttr(filepath.Join(dev, "bonding_slave/perm_hwaddr")),
		MTU:                 readInt(filepath.Join(dev, "mtu")),
		OperState:           readAttr(filepath.Join(dev, "operstate")),
		SpeedMbps:           readInt(filepath.Join(dev, "speed")),
		Duplex:              readAttr(filepath.Join(dev, "duplex")),
		// The driver of the parent device, read from the parent: an
		// interface has no driver of its own. Not the PCI driver: under
		// virtio the parent runs virtio_net while PCI runs virtio-pci.
		Driver:     linkBase(filepath.Join(chain[0].dir, "driver")),
		PCIAddress: pciAddress(chain),
		Master:     linkBase(filepath.Join(dev, "master")),
	}
}

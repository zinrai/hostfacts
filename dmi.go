package main

import (
	"fmt"
	"path/filepath"
)

type dmiFacts struct {
	System    dmiSystem    `json:"system"`
	Baseboard dmiBaseboard `json:"baseboard"`
	Chassis   dmiChassis   `json:"chassis"`
	BIOS      dmiBIOS      `json:"bios"`
}

type dmiSystem struct {
	Vendor  string `json:"vendor,omitempty"`
	Product string `json:"product,omitempty"`
	Version string `json:"version,omitempty"`
	Serial  string `json:"serial,omitempty"`
	UUID    string `json:"uuid,omitempty"`
}

type dmiBaseboard struct {
	Vendor  string `json:"vendor,omitempty"`
	Product string `json:"product,omitempty"`
	Version string `json:"version,omitempty"`
	Serial  string `json:"serial,omitempty"`
}

type dmiChassis struct {
	Vendor string `json:"vendor,omitempty"`
	Type   *int64 `json:"type,omitempty"`
	Serial string `json:"serial,omitempty"`
}

type dmiBIOS struct {
	Vendor  string `json:"vendor,omitempty"`
	Version string `json:"version,omitempty"`
	Date    string `json:"date,omitempty"`
}

// collectDMI reads the kernel's decoded DMI attributes, not the raw SMBIOS
// table: the kernel already parses these, and only memory needs the table.
func collectDMI(root string, f *facts) error {
	dir := filepath.Join(root, "sys/class/dmi/id")
	// Stop, not omit: every amd64 server and virtual machine has SMBIOS, so
	// its absence is a fault, and an output without dmi would look like
	// hardware without serials.
	if !exists(dir) {
		return fmt.Errorf("%s is missing: hostfacts needs SMBIOS", dir)
	}
	attr := func(name string) string { return readAttr(filepath.Join(dir, name)) }
	f.DMI = &dmiFacts{
		System: dmiSystem{
			Vendor:  attr("sys_vendor"),
			Product: attr("product_name"),
			Version: attr("product_version"),
			Serial:  attr("product_serial"),
			UUID:    attr("product_uuid"),
		},
		Baseboard: dmiBaseboard{
			Vendor:  attr("board_vendor"),
			Product: attr("board_name"),
			Version: attr("board_version"),
			Serial:  attr("board_serial"),
		},
		Chassis: dmiChassis{
			Vendor: attr("chassis_vendor"),
			Type:   readInt(filepath.Join(dir, "chassis_type")),
			Serial: attr("chassis_serial"),
		},
		BIOS: dmiBIOS{
			Vendor:  attr("bios_vendor"),
			Version: attr("bios_version"),
			Date:    attr("bios_date"),
		},
	}
	return nil
}

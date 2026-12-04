package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type memoryFacts struct {
	TotalBytes int64            `json:"total_bytes"`
	Modules    []memoryModule   `json:"modules,omitempty"`
	EDAC       []edacController `json:"edac,omitempty"`
}

type edacController struct {
	Name    string     `json:"name"`
	MCName  string     `json:"mc_name,omitempty"`
	CECount *int64     `json:"ce_count,omitempty"`
	UECount *int64     `json:"ue_count,omitempty"`
	DIMMs   []edacDIMM `json:"dimms,omitempty"`
}

type edacDIMM struct {
	Name     string `json:"name"`
	Label    string `json:"label,omitempty"`
	Location string `json:"location,omitempty"`
	SizeMB   *int64 `json:"size_mb,omitempty"`
	CECount  *int64 `json:"ce_count,omitempty"`
	UECount  *int64 `json:"ue_count,omitempty"`
}

func collectMemory(root string, f *facts) error {
	total, err := readMemTotal(filepath.Join(root, "proc/meminfo"))
	if err != nil {
		return err
	}
	modules, err := readMemoryModules(filepath.Join(root, "sys/firmware/dmi/tables/DMI"))
	if err != nil {
		return err
	}
	edac, err := readEDAC(filepath.Join(root, "sys/devices/system/edac/mc"))
	if err != nil {
		return err
	}
	f.Memory = &memoryFacts{TotalBytes: total, Modules: modules, EDAC: edac}
	return nil
}

func readMemTotal(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 || fields[0] != "MemTotal:" {
			continue
		}
		kb, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return 0, err
		}
		return kb * 1024, nil
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("MemTotal not found in %s", path)
}

// readMemoryModules stops the run when the table cannot be read, for the
// reason collectDMI does: without it the slots would look empty of serials.
func readMemoryModules(path string) ([]memoryModule, error) {
	table, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("SMBIOS table: %w", err)
	}
	structures, err := parseSMBIOS(table)
	if err != nil {
		return nil, err
	}
	var modules []memoryModule
	for _, s := range structures {
		if s.typ == smbiosTypeMemoryDevice {
			modules = append(modules, memoryModuleFrom(s))
		}
	}
	return modules, nil
}

var (
	edacMCPattern   = regexp.MustCompile(`^mc[0-9]+$`)
	edacDIMMPattern = regexp.MustCompile(`^(dimm|rank)[0-9]+$`)
)

func readEDAC(base string) ([]edacController, error) {
	names, err := listDir(base)
	if err != nil {
		return nil, err
	}
	var controllers []edacController
	for _, name := range names {
		if !edacMCPattern.MatchString(name) {
			continue
		}
		mc, err := readEDACController(filepath.Join(base, name))
		if err != nil {
			return nil, err
		}
		controllers = append(controllers, mc)
	}
	return controllers, nil
}

func readEDACController(dir string) (edacController, error) {
	mc := edacController{
		Name:    filepath.Base(dir),
		MCName:  readAttr(filepath.Join(dir, "mc_name")),
		CECount: readInt(filepath.Join(dir, "ce_count")),
		UECount: readInt(filepath.Join(dir, "ue_count")),
	}
	names, err := listDir(dir)
	if err != nil {
		return mc, err
	}
	for _, name := range names {
		if !edacDIMMPattern.MatchString(name) {
			continue
		}
		d := filepath.Join(dir, name)
		mc.DIMMs = append(mc.DIMMs, edacDIMM{
			Name:     name,
			Label:    readAttr(filepath.Join(d, "dimm_label")),
			Location: readAttr(filepath.Join(d, "dimm_location")),
			SizeMB:   readInt(filepath.Join(d, "size")),
			CECount:  readInt(filepath.Join(d, "dimm_ce_count")),
			UECount:  readInt(filepath.Join(d, "dimm_ue_count")),
		})
	}
	return mc, nil
}

type memoryModule struct {
	Locator            string `json:"locator"`
	BankLocator        string `json:"bank_locator,omitempty"`
	Installed          bool   `json:"installed"`
	SizeMB             *int64 `json:"size_mb,omitempty"`
	Type               string `json:"type,omitempty"`
	SpeedMTs           *int64 `json:"speed_mts,omitempty"`
	ConfiguredSpeedMTs *int64 `json:"configured_speed_mts,omitempty"`
	Rank               *int64 `json:"rank,omitempty"`
	Manufacturer       string `json:"manufacturer,omitempty"`
	Serial             string `json:"serial,omitempty"`
	PartNumber         string `json:"part_number,omitempty"`
	AssetTag           string `json:"asset_tag,omitempty"`
}

// memoryModuleFrom decodes a type 17 Memory Device (DSP0134, section 7.18).
// Empty slots are kept: which slots are free is a fact siteops need.
func memoryModuleFrom(s smbiosStructure) memoryModule {
	m := memoryModule{
		Locator:      s.str(0x10),
		BankLocator:  s.str(0x11),
		Manufacturer: s.str(0x17),
		Serial:       s.str(0x18),
		AssetTag:     s.str(0x19),
		PartNumber:   s.str(0x1A),
	}
	m.Installed, m.SizeMB = moduleSize(s)
	if t, ok := s.u8(0x12); ok {
		m.Type = memoryTypeName(t)
	}
	m.SpeedMTs = moduleSpeed(s, 0x15, 0x54)
	m.ConfiguredSpeedMTs = moduleSpeed(s, 0x20, 0x58)
	if attr, ok := s.u8(0x1B); ok && attr&0x0F != 0 {
		r := int64(attr & 0x0F)
		m.Rank = &r
	}
	return m
}

func moduleSize(s smbiosStructure) (bool, *int64) {
	v, ok := s.u16(0x0C)
	if !ok || v == 0 {
		return false, nil
	}
	if v == 0xFFFF {
		return true, nil
	}
	var mb int64
	switch {
	case v == 0x7FFF:
		ext, ok := s.u32(0x1C)
		if !ok {
			return true, nil
		}
		mb = int64(ext & 0x7FFFFFFF)
	case v&0x8000 != 0:
		mb = int64(v&0x7FFF) / 1024
	default:
		mb = int64(v)
	}
	return true, &mb
}

// The 32-bit field at extOff, not the 16-bit one, when that holds 0xFFFF:
// SMBIOS 3.3 moved speeds beyond 65535 MT/s there.
func moduleSpeed(s smbiosStructure, off, extOff int) *int64 {
	v, ok := s.u16(off)
	if !ok || v == 0 {
		return nil
	}
	if v != 0xFFFF {
		speed := int64(v)
		return &speed
	}
	ext, ok := s.u32(extOff)
	if !ok {
		return nil
	}
	speed := int64(ext & 0x7FFFFFFF)
	return &speed
}

var memoryTypeNames = map[uint8]string{
	0x01: "Other", 0x02: "Unknown", 0x03: "DRAM", 0x07: "RAM", 0x0F: "SDRAM",
	0x12: "DDR", 0x13: "DDR2", 0x14: "DDR2 FB-DIMM", 0x18: "DDR3", 0x19: "FBD2",
	0x1A: "DDR4", 0x1B: "LPDDR", 0x1C: "LPDDR2", 0x1D: "LPDDR3", 0x1E: "LPDDR4",
	0x1F: "Logical non-volatile device", 0x20: "HBM", 0x21: "HBM2", 0x22: "DDR5",
	0x23: "LPDDR5", 0x24: "HBM3",
}

func memoryTypeName(t uint8) string {
	if name, ok := memoryTypeNames[t]; ok {
		return name
	}
	return fmt.Sprintf("0x%02X", t)
}

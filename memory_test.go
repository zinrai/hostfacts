package main

import (
	"strings"
	"testing"
)

func TestMemoryModuleKeepsSlotSerialAndExtendedSize(t *testing.T) {
	modules := mustParseModules(t, smbiosTable(type17{
		size: 0x7FFF, extendedSize: 65536, memoryType: 0x22, speed: 4800,
		strs: []string{"DIMM A3", "P0 CHANNEL A", "Hynix", "34F74D7D", "", "HMCG94AEBRA"},
	}))

	m := modules[0]
	if m.Locator != "DIMM A3" || m.Serial != "34F74D7D" || m.PartNumber != "HMCG94AEBRA" {
		t.Errorf("strings resolved to %+v", m)
	}
	if !m.Installed || m.SizeMB == nil || *m.SizeMB != 65536 {
		t.Errorf("size: installed=%v size=%v, want 65536 MB", m.Installed, m.SizeMB)
	}
	if m.Type != "DDR5" {
		t.Errorf("type = %q, want DDR5", m.Type)
	}
}

func TestEmptySlotIsReportedAsNotInstalled(t *testing.T) {
	modules := mustParseModules(t, smbiosTable(
		type17{size: 0, strs: []string{"DIMM B0", "", "", "", "", ""}},
	))

	if len(modules) != 1 || modules[0].Installed || modules[0].Locator != "DIMM B0" {
		t.Errorf("modules = %+v, want one empty slot DIMM B0", modules)
	}
}

func TestMissingSMBIOSTableStopsTheRun(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"proc/meminfo": "MemTotal:       16384000 kB\n"})

	err := collectMemory(root, &facts{})

	if err == nil || !strings.Contains(err.Error(), "SMBIOS table") {
		t.Errorf("err = %v, want one naming the SMBIOS table", err)
	}
}

func TestMeminfoWithoutMemTotalStopsTheRun(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"proc/meminfo": "MemFree:        1024 kB\n"})

	err := collectMemory(root, &facts{})

	if err == nil || !strings.Contains(err.Error(), "MemTotal not found") {
		t.Errorf("err = %v, want one saying MemTotal was not found", err)
	}
}

func mustParseModules(t *testing.T, table []byte) []memoryModule {
	t.Helper()
	structures, err := parseSMBIOS(table)
	if err != nil {
		t.Fatal(err)
	}
	var modules []memoryModule
	for _, s := range structures {
		modules = append(modules, memoryModuleFrom(s))
	}
	return modules
}

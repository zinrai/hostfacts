package main

import (
	"encoding/binary"
	"testing"
)

func TestStructuresFollowingAStringSetAreFound(t *testing.T) {
	structures, err := parseSMBIOS(smbiosTable(
		type17{size: 16384, strs: []string{"DIMM A0", "", "", "", "", ""}},
		type17{size: 16384, strs: []string{"DIMM A1", "", "", "", "", ""}},
	))
	if err != nil {
		t.Fatal(err)
	}

	if len(structures) != 2 || structures[1].str(0x10) != "DIMM A1" {
		t.Errorf("structures = %+v, want two with the second at DIMM A1", structures)
	}
}

func TestUnterminatedStringSetIsRejected(t *testing.T) {
	table := smbiosTable(type17{size: 16384, strs: []string{"DIMM A0"}})
	truncated := table[:0x28+len("DIMM A0")+1]

	if _, err := parseSMBIOS(truncated); err == nil {
		t.Error("parseSMBIOS accepted a string set without its terminator")
	}
}

type type17 struct {
	size            uint16
	extendedSize    uint32
	memoryType      uint8
	speed           uint16
	configuredSpeed uint16
	rank            uint8
	strs            []string // locator, bank, manufacturer, serial, asset, part
}

// smbiosTable encodes type 17 structures in SMBIOS 3.x layout, followed by
// an end-of-table structure.
func smbiosTable(modules ...type17) []byte {
	var table []byte
	for _, m := range modules {
		f := make([]byte, 0x28)
		f[0], f[1] = smbiosTypeMemoryDevice, 0x28
		binary.LittleEndian.PutUint16(f[0x0C:], m.size)
		f[0x12] = m.memoryType
		binary.LittleEndian.PutUint16(f[0x15:], m.speed)
		binary.LittleEndian.PutUint16(f[0x20:], m.configuredSpeed)
		f[0x1B] = m.rank
		binary.LittleEndian.PutUint32(f[0x1C:], m.extendedSize)
		strs := stringRefs(f, m.strs, 0x10, 0x11, 0x17, 0x18, 0x19, 0x1A)
		table = append(table, f...)
		table = append(table, strs...)
	}
	return append(table, smbiosTypeEndOfTable, 4, 0, 0, 0, 0)
}

// stringRefs writes string indexes at offs and returns the string set.
// An empty string gets index 0, not an entry: an empty entry would end the
// set early, and real tables never contain one.
func stringRefs(f []byte, strs []string, offs ...int) []byte {
	var set []byte
	idx := byte(0)
	for i, s := range strs {
		if s == "" {
			continue
		}
		idx++
		f[offs[i]] = idx
		set = append(set, append([]byte(s), 0)...)
	}
	if len(set) == 0 {
		return []byte{0, 0}
	}
	return append(set, 0)
}

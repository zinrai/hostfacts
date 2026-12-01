package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
)

const (
	smbiosTypeMemoryDevice = 17
	smbiosTypeEndOfTable   = 127
)

type smbiosStructure struct {
	typ       byte
	formatted []byte
	strings   []string
}

// parseSMBIOS splits the raw structure table exported at
// /sys/firmware/dmi/tables/DMI (SMBIOS spec DSP0134, section 6.1).
func parseSMBIOS(table []byte) ([]smbiosStructure, error) {
	var out []smbiosStructure
	off := 0
	for off+4 <= len(table) {
		s, next, err := parseStructure(table, off)
		if err != nil {
			return nil, err
		}
		if s.typ == smbiosTypeEndOfTable {
			break
		}
		out = append(out, s)
		off = next
	}
	return out, nil
}

func parseStructure(table []byte, off int) (smbiosStructure, int, error) {
	length := int(table[off+1])
	if length < 4 || off+length > len(table) {
		return smbiosStructure{}, 0, fmt.Errorf("malformed SMBIOS structure at offset %d", off)
	}
	strs := table[off+length:]
	end := bytes.Index(strs, []byte{0, 0})
	if end < 0 {
		return smbiosStructure{}, 0, fmt.Errorf("unterminated SMBIOS string set at offset %d", off)
	}
	s := smbiosStructure{typ: table[off], formatted: table[off : off+length]}
	if end > 0 {
		s.strings = strings.Split(string(strs[:end]), "\x00")
	}
	return s, off + length + end + 2, nil
}

// Index 0 is empty, not an error: the spec uses it for "no string".
func (s smbiosStructure) str(off int) string {
	idx, ok := s.u8(off)
	if !ok || idx == 0 || int(idx) > len(s.strings) {
		return ""
	}
	return strings.TrimSpace(s.strings[idx-1])
}

func (s smbiosStructure) u8(off int) (uint8, bool) {
	if off+1 > len(s.formatted) {
		return 0, false
	}
	return s.formatted[off], true
}

func (s smbiosStructure) u16(off int) (uint16, bool) {
	if off+2 > len(s.formatted) {
		return 0, false
	}
	return binary.LittleEndian.Uint16(s.formatted[off:]), true
}

func (s smbiosStructure) u32(off int) (uint32, bool) {
	if off+4 > len(s.formatted) {
		return 0, false
	}
	return binary.LittleEndian.Uint32(s.formatted[off:]), true
}

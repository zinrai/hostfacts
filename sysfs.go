package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Empty, not an error, when unreadable: sysfs attributes vary by driver, and
// some return EINVAL when unsupported (speed on a down link).
// The value is returned with the kernel's markers for "unknown" (-1,
// "unknown", 255) left in: deciding which values are not values needs
// knowledge per attribute that can be wrong and must follow the kernel.
func readAttr(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readInt(path string) *int64 {
	s := readAttr(path)
	if s == "" {
		return nil
	}
	// Base 10, not 0: a leading zero would read as octal. Hex IDs are kept
	// as strings and never come through here.
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil
	}
	return &v
}

func readBool(path string) *bool {
	v := readInt(path)
	if v == nil {
		return nil
	}
	b := *v != 0
	return &b
}

func linkBase(path string) string {
	target, err := os.Readlink(path)
	if err != nil {
		return ""
	}
	return filepath.Base(target)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// A missing directory is an absent subsystem, not an error.
func listDir(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}

type sysDevice struct {
	dir       string
	subsystem string
}

// realDevice resolves a class link (/sys/class/block/sda) to the device
// directory under /sys/devices, the only place hierarchy may be examined
// (Documentation/admin-guide/sysfs-rules.rst).
func realDevice(path string) string {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	return real
}

// ancestors returns the devices above dev, nearest first. A directory is a
// device when it has a subsystem link; glue directories such as
// /sys/devices/virtual/net have none.
// Walked by subsystem, not by the "device" link or by position in the path:
// sysfs-rules.rst allows only this way to find a parent.
func ancestors(dev string) []sysDevice {
	var chain []sysDevice
	for dir := filepath.Dir(dev); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if s := linkBase(filepath.Join(dir, "subsystem")); s != "" {
			chain = append(chain, sysDevice{dir: dir, subsystem: s})
		}
	}
	return chain
}

func nearest(chain []sysDevice, subsystem string) string {
	for _, d := range chain {
		if d.subsystem == subsystem {
			return d.dir
		}
	}
	return ""
}

// pciAddress returns the kernel name of the closest PCI ancestor: the NIC
// itself, or the HBA a SATA disk sits behind.
func pciAddress(chain []sysDevice) string {
	pci := nearest(chain, "pci")
	if pci == "" {
		return ""
	}
	return filepath.Base(pci)
}

// uevent, not a guess from the path: the kernel states properties such as
// DEVTYPE there.
func ueventValue(dev, key string) string {
	b, err := os.ReadFile(filepath.Join(dev, "uevent"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && k == key {
			return v
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

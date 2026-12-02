package main

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"syscall"
)

type netAddress struct {
	Interface    string `json:"interface"`
	Address      string `json:"address"`
	PrefixLength int    `json:"prefix_length"`
	Scope        int    `json:"scope"`
}

// readAddresses asks the kernel for the addresses of every interface over
// rtnetlink, not procfs or sysfs: neither holds an interface's IPv4
// addresses. Every interface, not only those collectNet reports: a
// server's address is on its bond, bridge or VLAN, not on its NICs.
func readAddresses(root string) ([]netAddress, error) {
	rib, err := syscall.NetlinkRIB(syscall.RTM_GETADDR, syscall.AF_UNSPEC)
	if err != nil {
		return nil, fmt.Errorf("rtnetlink: %w", err)
	}
	return parseAddresses(rib, interfaceNames(filepath.Join(root, "sys/class/net")))
}

// interfaceNames maps an interface's index to its name, from sysfs, not
// from IFA_LABEL: the kernel gives that label to IPv4 addresses only.
func interfaceNames(base string) map[uint32]string {
	names := map[uint32]string{}
	entries, _ := listDir(base)
	for _, name := range entries {
		if index := readInt(filepath.Join(base, name, "ifindex")); index != nil {
			names[uint32(*index)] = name
		}
	}
	return names
}

func parseAddresses(rib []byte, names map[uint32]string) ([]netAddress, error) {
	messages, err := syscall.ParseNetlinkMessage(rib)
	if err != nil {
		return nil, fmt.Errorf("rtnetlink: %w", err)
	}
	addresses := []netAddress{}
	for _, m := range messages {
		if m.Header.Type != syscall.RTM_NEWADDR {
			continue
		}
		a, ok, err := parseAddress(m, names)
		if err != nil {
			return nil, err
		}
		if ok {
			addresses = append(addresses, a)
		}
	}
	slices.SortFunc(addresses, func(a, b netAddress) int {
		return cmp.Or(cmp.Compare(a.Interface, b.Interface), cmp.Compare(a.Address, b.Address))
	})
	return addresses, nil
}

// parseAddress reads one RTM_NEWADDR message: a struct ifaddrmsg (family,
// prefix length, flags, scope, interface index) followed by attributes.
func parseAddress(m syscall.NetlinkMessage, names map[uint32]string) (netAddress, bool, error) {
	if len(m.Data) < syscall.SizeofIfAddrmsg {
		return netAddress{}, false, errors.New("rtnetlink: short address message")
	}
	prefixLength, scope := m.Data[1], m.Data[3]
	index := binary.NativeEndian.Uint32(m.Data[4:8])
	// Skipped, not an error: an interface removed between the dump and the
	// sysfs read is gone.
	name, ok := names[index]
	if !ok {
		return netAddress{}, false, nil
	}
	attrs, err := syscall.ParseNetlinkRouteAttr(&m)
	if err != nil {
		return netAddress{}, false, fmt.Errorf("rtnetlink: %w", err)
	}
	var local, address []byte
	for _, a := range attrs {
		switch a.Attr.Type {
		case syscall.IFA_LOCAL:
			local = a.Value
		case syscall.IFA_ADDRESS:
			address = a.Value
		}
	}
	// IFA_LOCAL first, not IFA_ADDRESS: on a point-to-point link
	// IFA_ADDRESS is the peer's address. IPv6 sends IFA_ADDRESS alone.
	ip := address
	if len(local) > 0 {
		ip = local
	}
	if len(ip) == 0 {
		return netAddress{}, false, nil
	}
	return netAddress{Interface: name, Address: net.IP(ip).String(), PrefixLength: int(prefixLength), Scope: int(scope)}, true, nil
}

package main

import (
	"encoding/binary"
	"net"
	"slices"
	"syscall"
	"testing"
)

func TestAddressesAreReportedForEveryInterfaceAsTheKernelHasThem(t *testing.T) {
	names := map[uint32]string{1: "lo", 2: "bond0.100"}
	rib := slices.Concat(
		addressMessage(syscall.AF_INET, 2, 24, 0, "10.1.2.3", "10.1.2.254"),
		addressMessage(syscall.AF_INET6, 2, 64, 0, "", "2001:db8:0:0::1"),
		addressMessage(syscall.AF_INET, 1, 8, 254, "127.0.0.1", "127.0.0.1"),
		// An interface removed between the dump and the sysfs read.
		addressMessage(syscall.AF_INET, 99, 24, 0, "192.0.2.1", "192.0.2.1"),
	)

	got, err := parseAddresses(rib, names)
	if err != nil {
		t.Fatal(err)
	}

	want := []netAddress{
		{Interface: "bond0.100", Address: "10.1.2.3", PrefixLength: 24, Scope: 0},
		{Interface: "bond0.100", Address: "2001:db8::1", PrefixLength: 64, Scope: 0},
		{Interface: "lo", Address: "127.0.0.1", PrefixLength: 8, Scope: 254},
	}
	if !slices.Equal(got, want) {
		t.Errorf("addresses = %+v, want %+v", got, want)
	}
}

func TestInterfaceIndexesAreReadFromSysfs(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		netBond + "/ifindex":         "5\n",
		pciNIC + "/net/eth0/ifindex": "2\n",
	})
	linkTree(t, root, map[string]string{
		"sys/class/net/bond0": netBond,
		"sys/class/net/eth0":  pciNIC + "/net/eth0",
	})

	names := interfaceNames(root + "/sys/class/net")

	if names[5] != "bond0" || names[2] != "eth0" {
		t.Errorf("names = %v, want 5 bond0 and 2 eth0", names)
	}
}

// addressMessage encodes an RTM_NEWADDR message as the kernel sends it:
// struct nlmsghdr, struct ifaddrmsg, then IFA_LOCAL and IFA_ADDRESS
// attributes, each padded to four bytes. An empty local is left out, as
// the kernel does for IPv6.
func addressMessage(family byte, index uint32, prefix, scope byte, local, address string) []byte {
	body := []byte{family, prefix, 0, scope, 0, 0, 0, 0}
	binary.NativeEndian.PutUint32(body[4:], index)
	if local != "" {
		body = append(body, attribute(syscall.IFA_LOCAL, ipBytes(local))...)
	}
	body = append(body, attribute(syscall.IFA_ADDRESS, ipBytes(address))...)
	header := make([]byte, syscall.NLMSG_HDRLEN)
	binary.NativeEndian.PutUint32(header[0:], uint32(len(header)+len(body)))
	binary.NativeEndian.PutUint16(header[4:], syscall.RTM_NEWADDR)
	return append(header, body...)
}

func attribute(kind uint16, value []byte) []byte {
	a := make([]byte, 4, 4+len(value)+3)
	binary.NativeEndian.PutUint16(a[0:], uint16(4+len(value)))
	binary.NativeEndian.PutUint16(a[2:], kind)
	a = append(a, value...)
	for len(a)%4 != 0 {
		a = append(a, 0)
	}
	return a
}

func ipBytes(s string) []byte {
	ip := net.ParseIP(s)
	if v4 := ip.To4(); v4 != nil {
		return v4
	}
	return ip
}

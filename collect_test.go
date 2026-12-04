package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	// Every producer's records conform to recordSchema; hostfactsSchema
	// narrows it to the kinds hostfacts prints.
	recordSchema    = "record.schema.json"
	hostfactsSchema = "hostfacts.schema.json"
)

func TestBlockedCollectorIsNamedOnTimeout(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	collectors := []collector{
		{name: "os", collect: func(string, *facts) error { return nil }},
		{name: "pci", collect: func(string, *facts) error { <-block; return nil }},
	}

	_, err := collectFacts(collectors, "/", 50*time.Millisecond)
	if err == nil || !strings.HasSuffix(err.Error(), ": pci") {
		t.Errorf("err = %v, want a timeout naming pci alone", err)
	}
}

func TestCollectorErrorStopsTheRun(t *testing.T) {
	collectors := []collector{
		{name: "memory", collect: func(string, *facts) error { return errors.New("malformed SMBIOS structure") }},
	}

	_, err := collectFacts(collectors, "/", time.Second)
	if err == nil || !strings.HasPrefix(err.Error(), "memory: ") {
		t.Errorf("err = %v, want an error naming memory", err)
	}
}

func TestFullHostRecordsConformToSchema(t *testing.T) {
	for _, r := range mustCollect(t, fullHost(t)) {
		if err := validate(t, hostfactsSchema, r); err != nil {
			t.Errorf("%s: %#v", r.Kind, err)
		}
	}
}

func TestBareHostRecordsConformToSchema(t *testing.T) {
	for _, r := range mustCollect(t, bareHost(t)) {
		if err := validate(t, hostfactsSchema, r); err != nil {
			t.Errorf("%s: %#v", r.Kind, err)
		}
	}
}

// Checked against recordSchema itself, not only the copy hostfactsSchema
// carries: this is the file other producers are held to.
func TestRecordsConformToTheSchemaEveryProducerFollows(t *testing.T) {
	for _, r := range mustCollect(t, fullHost(t)) {
		if err := validate(t, recordSchema, r); err != nil {
			t.Errorf("%s: %#v", r.Kind, err)
		}
	}
}

// A consumer may validate with hostfactsSchema alone; it must then enforce
// the record form too, here that host is not empty.
func TestHostfactsSchemaEnforcesTheRecordForm(t *testing.T) {
	r := mustCollect(t, bareHost(t))[0]
	r.Host = ""

	if err := validate(t, hostfactsSchema, r); err == nil {
		t.Error("hostfacts schema accepts a record without host")
	}
}

func TestRecordOfAnotherProducerConformsToRecordSchemaOnly(t *testing.T) {
	raid := record{
		Kind: "raid", KindVersion: 1, Host: "node01", MachineID: fakeMachineID, GeneratedAt: "2026-12-01T10:00:00Z",
		Producer: "raid-wrapper", ProducerVersion: "1", Data: map[string]any{"controllers": []any{}},
	}

	if err := validate(t, recordSchema, raid); err != nil {
		t.Errorf("record schema rejects another producer's record: %#v", err)
	}
	if err := validate(t, hostfactsSchema, raid); err == nil {
		t.Error("hostfacts schema accepts a kind hostfacts does not print")
	}
}

// A name no property of the kind has would tell a reader nothing, and it
// would list the servers of one model one by one without anyone seeing
// why. Against the schema, not the data of a test host: that host has no
// address.
func TestPerHostNamesPropertiesOfItsKindsData(t *testing.T) {
	defs := mustReadSchema(t, hostfactsSchema)["$defs"].(map[string]any)

	for _, r := range mustCollect(t, bareHost(t)) {
		defined := map[string]bool{}
		notePropertyNames(defs, defs[r.Kind], defined)
		if i := slices.IndexFunc(r.PerHost, func(key string) bool { return !defined[key] }); i >= 0 {
			t.Errorf("%s: per_host names %q, which the data of %s in %s does not define", r.Kind, r.PerHost[i], r.Kind, hostfactsSchema)
		}
	}
}

func notePropertyNames(defs map[string]any, schema any, names map[string]bool) {
	object, _ := schema.(map[string]any)
	if ref, ok := object["$ref"].(string); ok {
		notePropertyNames(defs, defs[strings.TrimPrefix(ref, "#/$defs/")], names)
	}
	properties, _ := object["properties"].(map[string]any)
	for name := range properties {
		names[name] = true
	}
	for _, sub := range object {
		notePropertyNames(defs, sub, names)
	}
}

// A consumer told "no line means not collected" relies on every kind being
// there, and puts the lines of a run together again by machine_id and
// generated_at.
func TestEveryKindIsPrintedOncePerRunWithOneIdentityAndTimestamp(t *testing.T) {
	records := mustCollect(t, bareHost(t))

	var kinds []string
	for _, r := range records {
		kinds = append(kinds, r.Kind)
		if r.Host != "node01" || r.MachineID != fakeMachineID || r.GeneratedAt != records[0].GeneratedAt {
			t.Errorf("%s: %q %s at %s, want node01 %s at %s", r.Kind, r.Host, r.MachineID, r.GeneratedAt, fakeMachineID, records[0].GeneratedAt)
		}
	}
	want := []string{"os", "dmi", "cpu", "memory", "pci", "block", "net"}
	if !slices.Equal(kinds, want) {
		t.Errorf("kinds = %v, want %v", kinds, want)
	}
}

// The schema check covers only fields the fixture sets: an unset field is
// omitted from the output and never meets the schema.
func TestFullHostSetsEveryOutputField(t *testing.T) {
	records := mustCollect(t, fullHost(t))

	for _, field := range unsetFields(records) {
		t.Errorf("fullHost leaves %s unset; extend the fixture", field)
	}
}

// hostfactsSchema carries its own copy of the record form so that a
// validator needs no second file; the copy must not drift from recordSchema.
func TestHostfactsSchemaCarriesTheRecordSchemaUnchanged(t *testing.T) {
	want := mustReadSchema(t, recordSchema)
	delete(want, "$schema")
	got := mustReadSchema(t, hostfactsSchema)["$defs"].(map[string]any)["record"]

	if !reflect.DeepEqual(got, want) {
		t.Errorf("$defs/record of %s differs from %s", hostfactsSchema, recordSchema)
	}
}

// Closed objects make the schema check catch a field the code outputs but
// the schema does not define.
func TestEveryObjectInBothSchemasIsClosed(t *testing.T) {
	for _, file := range []string{recordSchema, hostfactsSchema} {
		schema := mustReadSchema(t, file)
		// The oneOf branches of hostfactsSchema only narrow properties of
		// the closed record they refer to; they cannot admit a property.
		delete(schema, "oneOf")

		for _, path := range openObjects(schema, file+"#") {
			t.Errorf("%s defines properties but does not set additionalProperties to false", path)
		}
	}
}

func mustReadSchema(t *testing.T, file string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(b, &schema); err != nil {
		t.Fatal(err)
	}
	return schema
}

func mustCollect(t *testing.T, root string) []record {
	t.Helper()
	records, err := collect("v0.0.0-test", root, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return records
}

// validate returns a *jsonschema.ValidationError; format it with %#v to see
// every failing location, not only the root.
func validate(t *testing.T, schemaFile string, r record) error {
	t.Helper()
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	schema, err := c.Compile(schemaFile)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return schema.Validate(instance)
}

// unsetFields returns the exported struct fields, as Type.Field, that are
// zero in every value reachable from v.
func unsetFields(v any) []string {
	set := map[string]bool{}
	markSetFields(reflect.ValueOf(v), set)
	var unset []string
	for field, ok := range set {
		if !ok {
			unset = append(unset, field)
		}
	}
	slices.Sort(unset)
	return unset
}

func markSetFields(v reflect.Value, set map[string]bool) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			markSetFields(v.Elem(), set)
		}
	case reflect.Slice:
		for i := range v.Len() {
			markSetFields(v.Index(i), set)
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			markSetFields(v.MapIndex(k), set)
		}
	case reflect.Struct:
		markStructFields(v, set)
	}
}

func markStructFields(v reflect.Value, set map[string]bool) {
	typ := v.Type()
	for i := range typ.NumField() {
		f := typ.Field(i)
		if !f.IsExported() {
			continue
		}
		key := typ.Name() + "." + f.Name
		set[key] = set[key] || !v.Field(i).IsZero()
		markSetFields(v.Field(i), set)
	}
}

// openObjects returns the JSON pointers of schemas that define properties
// without closing the object.
func openObjects(node any, path string) []string {
	var open []string
	switch n := node.(type) {
	case map[string]any:
		if _, ok := n["properties"]; ok && n["additionalProperties"] != false {
			open = append(open, path)
		}
		for k, v := range n {
			open = append(open, openObjects(v, path+"/"+k)...)
		}
	case []any:
		for i, v := range n {
			open = append(open, openObjects(v, fmt.Sprintf("%s/%d", path, i))...)
		}
	}
	return open
}

// bareHost returns a root holding only what every supported host has: procfs,
// os-release and SMBIOS. No devices.
func bareHost(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"proc/sys/kernel/hostname":  "node01\n",
		"etc/machine-id":            fakeMachineID + "\n",
		"proc/sys/kernel/osrelease": "6.12.94+deb13-amd64\n",
		"proc/sys/kernel/version":   "#1 SMP PREEMPT_DYNAMIC Debian 6.12.94-1\n",
		"etc/os-release":            "ID=debian\nVERSION_ID=\"13\"\nPRETTY_NAME=\"Debian GNU/Linux 13 (trixie)\"\n",
		"proc/cpuinfo": "processor\t: 0\nvendor_id\t: GenuineIntel\nmodel name\t: Intel(R) Xeon(R) Gold 6238 CPU @ 2.10GHz\nmicrocode\t: 0x5003604\n\n" +
			"processor\t: 1\nvendor_id\t: GenuineIntel\nmodel name\t: Intel(R) Xeon(R) Gold 6238 CPU @ 2.10GHz\nmicrocode\t: 0x5003604\n",
		"proc/meminfo": "MemTotal:       16384000 kB\n",
		"sys/devices/system/cpu/cpu0/topology/physical_package_id":  "0\n",
		"sys/devices/system/cpu/cpu0/topology/thread_siblings_list": "0\n",
		"sys/class/dmi/id/sys_vendor":                               "QEMU\n",
		"sys/firmware/dmi/tables/DMI":                               string(smbiosTable()),
	})
	return root
}

const fakeMachineID = "0123456789abcdef0123456789abcdef"

const (
	fakeNVMe   = "sys/devices/pci0000:00/0000:00:1d.0/0000:3b:00.0"
	fakeSubsys = "sys/devices/virtual/nvme-subsystem/nvme-subsys0"
	fakeHBA    = "sys/devices/pci0000:00/0000:00:17.0"
	fakeSATA   = fakeHBA + "/ata1/host0/target0:0:0/0:0:0:0"
	fakeNIC    = "sys/devices/pci0000:00/0000:00:1c.0/0000:5e:00.0"
	fakeBond   = "sys/devices/virtual/net/bond0"
)

// fullHost adds to bareHost every source the collectors read, with every
// attribute set: two CPU packages, an installed and an empty DIMM slot, an
// NVMe disk under a multipath subsystem, a partitioned SATA disk, and a NIC
// enslaved to a bond.
func fullHost(t *testing.T) string {
	t.Helper()
	root := bareHost(t)
	writeTree(t, root, map[string]string{
		"sys/class/dmi/id/sys_vendor":      "Wiwynn\n",
		"sys/class/dmi/id/product_name":    "SV7220G3\n",
		"sys/class/dmi/id/product_version": "1.0\n",
		"sys/class/dmi/id/product_serial":  "P100207834\n",
		"sys/class/dmi/id/product_uuid":    "0940853b-bf6b-4753-9ea0-0d4e6c7f2813\n",
		"sys/class/dmi/id/board_vendor":    "Wistron\n",
		"sys/class/dmi/id/board_name":      "SV7220G3\n",
		"sys/class/dmi/id/board_version":   "A01\n",
		"sys/class/dmi/id/board_serial":    "B5501N010001905000ABJ0B1\n",
		"sys/class/dmi/id/chassis_vendor":  "Wiwynn\n",
		"sys/class/dmi/id/chassis_type":    "23\n",
		"sys/class/dmi/id/chassis_serial":  "B9101N010038911000JGAKA1\n",
		"sys/class/dmi/id/bios_vendor":     "AMI\n",
		"sys/class/dmi/id/bios_version":    "V2.009\n",
		"sys/class/dmi/id/bios_date":       "04/17/2020\n",

		"sys/devices/system/cpu/cpu0/topology/physical_package_id":  "0\n",
		"sys/devices/system/cpu/cpu0/topology/thread_siblings_list": "0\n",
		"sys/devices/system/cpu/cpu1/topology/physical_package_id":  "1\n",
		"sys/devices/system/cpu/cpu1/topology/thread_siblings_list": "1\n",

		"sys/firmware/dmi/tables/DMI": string(smbiosTable(
			type17{
				size: 32768, memoryType: 0x1A, speed: 2933, configuredSpeed: 2666, rank: 2,
				strs: []string{"DIMM A0", "P0_Node0_Channel0_Dimm0", "Hynix", "34F74D63", "A0_AssetTag", "HMA84GR7CJR4N-WM"},
			},
			type17{size: 0, strs: []string{"DIMM A1", "", "", "", "", ""}},
		)),
		"sys/devices/system/edac/mc/mc0/mc_name":             "Skylake Socket#0 IMC#0\n",
		"sys/devices/system/edac/mc/mc0/ce_count":            "2\n",
		"sys/devices/system/edac/mc/mc0/ue_count":            "1\n",
		"sys/devices/system/edac/mc/mc0/dimm0/dimm_label":    "CPU_SrcID#0_MC#0_Chan#0_DIMM#0\n",
		"sys/devices/system/edac/mc/mc0/dimm0/dimm_location": "channel 0 slot 0\n",
		"sys/devices/system/edac/mc/mc0/dimm0/size":          "32768\n",
		"sys/devices/system/edac/mc/mc0/dimm0/dimm_ce_count": "2\n",
		"sys/devices/system/edac/mc/mc0/dimm0/dimm_ue_count": "1\n",

		fakeNVMe + "/vendor":              "0x1179\n",
		fakeNVMe + "/device":              "0x011a\n",
		fakeNVMe + "/subsystem_vendor":    "0x1179\n",
		fakeNVMe + "/subsystem_device":    "0x0001\n",
		fakeNVMe + "/class":               "0x010802\n",
		fakeNVMe + "/revision":            "0x01\n",
		fakeNVMe + "/numa_node":           "1\n",
		fakeNVMe + "/current_link_speed":  "8.0 GT/s PCIe\n",
		fakeNVMe + "/current_link_width":  "4\n",
		fakeNVMe + "/max_link_speed":      "8.0 GT/s PCIe\n",
		fakeNVMe + "/max_link_width":      "4\n",
		fakeNVMe + "/aer_dev_correctable": "RxErr 0\nBadTLP 3\nTOTAL_ERR_COR 3\n",
		fakeNVMe + "/aer_dev_nonfatal":    "Undefined 0\nTOTAL_ERR_NONFATAL 0\n",
		fakeNVMe + "/aer_dev_fatal":       "Undefined 0\nTOTAL_ERR_FATAL 0\n",
		"sys/bus/pci/slots/3/address":     "0000:3b:00\n",

		fakeSubsys + "/serial":                            "90LS1005T51M\n",
		fakeSubsys + "/model":                             "KXD51LN11T92 TOSHIBA\n",
		fakeSubsys + "/firmware_rev":                      "1CET6105\n",
		fakeSubsys + "/nvme0n1/uevent":                    "DEVTYPE=disk\n",
		fakeSubsys + "/nvme0n1/hidden":                    "0\n",
		fakeSubsys + "/nvme0n1/size":                      "3750748848\n",
		fakeSubsys + "/nvme0n1/wwid":                      "eui.00000000000000018ce38e0100a4b0e2\n",
		fakeSubsys + "/nvme0n1/queue/rotational":          "0\n",
		fakeSubsys + "/nvme0n1/queue/logical_block_size":  "512\n",
		fakeSubsys + "/nvme0n1/queue/physical_block_size": "4096\n",
		fakeNVMe + "/nvme/nvme0/nvme0c0n1/uevent":         "DEVTYPE=disk\n",
		fakeNVMe + "/nvme/nvme0/nvme0c0n1/hidden":         "1\n",

		fakeSATA + "/vendor":                "ATA\n",
		fakeSATA + "/model":                 "MZ7KH960HAJR\n",
		fakeSATA + "/rev":                   "HXM7\n",
		fakeSATA + "/wwid":                  "naa.5002538e00000001\n",
		fakeSATA + "/vpd_pg80":              "\x00\x80\x00\x0eS47PNA0M600001",
		fakeSATA + "/block/sda/uevent":      "DEVTYPE=disk\n",
		fakeSATA + "/block/sda/size":        "1875385008\n",
		fakeSATA + "/block/sda/removable":   "0\n",
		fakeSATA + "/block/sda/sda1/uevent": "DEVTYPE=partition\n",

		fakeNIC + "/net/eth0/address":                   "3c:fd:fe:00:00:aa\n",
		fakeNIC + "/net/eth0/bonding_slave/perm_hwaddr": "3c:fd:fe:00:00:01\n",
		fakeNIC + "/net/eth0/mtu":                       "9000\n",
		fakeNIC + "/net/eth0/operstate":                 "up\n",
		fakeNIC + "/net/eth0/speed":                     "25000\n",
		fakeNIC + "/net/eth0/duplex":                    "full\n",
		fakeBond + "/address":                           "3c:fd:fe:00:00:aa\n",
	})
	linkTree(t, root, map[string]string{
		"sys/bus/pci/devices/0000:3b:00.0": fakeNVMe,
		fakeNVMe + "/subsystem":            "sys/bus/pci",
		fakeNVMe + "/driver":               "sys/bus/pci/drivers/nvme",

		fakeNVMe + "/nvme/nvme0/subsystem":           "sys/class/nvme",
		fakeNVMe + "/nvme/nvme0/nvme0c0n1/subsystem": "sys/class/block",
		fakeSubsys + "/subsystem":                    "sys/class/nvme-subsystem",
		fakeSubsys + "/nvme0":                        fakeNVMe + "/nvme/nvme0",
		fakeSubsys + "/nvme0n1/subsystem":            "sys/class/block",
		"sys/class/block/nvme0n1":                    fakeSubsys + "/nvme0n1",
		"sys/class/block/nvme0c0n1":                  fakeNVMe + "/nvme/nvme0/nvme0c0n1",

		fakeHBA + "/subsystem":                 "sys/bus/pci",
		fakeSATA + "/subsystem":                "sys/bus/scsi",
		fakeSATA + "/block/sda/subsystem":      "sys/class/block",
		fakeSATA + "/block/sda/sda1/subsystem": "sys/class/block",
		"sys/class/block/sda":                  fakeSATA + "/block/sda",
		"sys/class/block/sda1":                 fakeSATA + "/block/sda/sda1",

		fakeNIC + "/subsystem":          "sys/bus/pci",
		fakeNIC + "/driver":             "sys/bus/pci/drivers/ixgbe",
		fakeNIC + "/net/eth0/subsystem": "sys/class/net",
		fakeNIC + "/net/eth0/master":    fakeBond,
		fakeBond + "/subsystem":         "sys/class/net",
		"sys/class/net/eth0":            fakeNIC + "/net/eth0",
		"sys/class/net/bond0":           fakeBond,
	})
	return root
}

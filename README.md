# hostfacts

hostfacts prints the hardware and OS facts of the local Linux host as JSON
Lines, one record per kind of fact: system and board serials, CPU packages,
memory slots with their serials, ECC counters, PCI devices with PCIe AER
counters, disks, NICs and the IP addresses of every interface.

It never runs a command. Every fact is read from what the kernel exports:
procfs, sysfs, the SMBIOS table and, for IP addresses, rtnetlink. It is a
single static binary that needs nothing else installed.

Each record is complete in itself. Facts that only a vendor tool can give
(hardware RAID, GPU, BMC) come from other producers printing records of the
same form, and concatenating lines merges them; see
[Other producers](#other-producers).

hostfacts reports facts only. It does not judge health, apply thresholds,
send or store its output: a counter is printed as a number, and what to do
with it is up to the consumer.

## Requirements

- Linux on amd64
- Root privileges (sudo)
- SMBIOS. Servers and the common hypervisors provide it; where
  `/sys/class/dmi/id` or the SMBIOS table is missing, hostfacts stops rather
  than print a host that looks like it has no serials.
- `/etc/machine-id`, which systemd maintains. Without a machine ID in it,
  hostfacts stops: its records could not be told from another host's.

## Installation

Download a package or the binary from
[Releases](https://github.com/zinrai/hostfacts/releases).

## Usage

```bash
$ sudo hostfacts
```

Print the version:
```bash
$ hostfacts -version
```

- `-timeout` (default `10s`): how long to wait for all collectors. A healthy
  run takes tens of milliseconds; a sysfs read can block on a wedged device,
  and when the time runs out hostfacts exits non-zero and names the
  collectors that did not finish.
- `-output FILE`: write to FILE instead of stdout. FILE is replaced in one
  rename, so a reader sees the previous run or this one, never a part; when
  the run fails, FILE is left as it was. It is created with mode 0640, since
  only root can read the serials: a reader that does not run as root needs
  the group, which a setgid directory gives every file created in it.

hostfacts must run as root: as non-root, serials and the SMBIOS table are
unreadable, and the output would look like absent hardware.

The output goes to stdout or to the file given. Send or store it with the
tools you already use; the examples here use `jq`:

```bash
$ sudo hostfacts | jq 'select(.kind == "memory") | .data.modules'
$ sudo hostfacts > "$(hostname).jsonl"
```

## Output

One line per kind, each a record:

```
{"kind":"dmi","kind_version":1,"host":"node01","machine_id":"0123456789abcdef0123456789abcdef","generated_at":"2026-12-01T10:26:31Z","producer":"hostfacts","producer_version":"1.2.3","data":{...}}
```

A record whose `data` has values every host has of its own, as a serial,
names their properties in `per_host`, between `producer_version` and
`data`: `"per_host":["serial","uuid"]` for dmi. Whoever reads the records
of many hosts then counts two servers of one model as the same thing,
without knowing what dmi is.

Two schemas (JSON Schema 2020-12) define a record, and the tests check every
record against both. Each stands alone.

- [record.schema.json](record.schema.json): the form of a record, shared with
  every other producer.
- [hostfacts.schema.json](hostfacts.schema.json): that form narrowed to the
  kinds hostfacts prints, with the `data` of each.

hostfacts prints the kinds `os`, `dmi`, `cpu`, `memory`, `pci`, `block` and
`net`, always all seven, and only after every one was collected: a missing
line means the run failed, never that there was nothing to report. A kind
with nothing to report carries an empty list. The records of one run share
`generated_at`.

hostfacts does not judge what the kernel reports: the values the kernel uses
for unknown, such as `-1` or `Unknown`, are printed as they are.

### Reading records over the years

- Ignore properties and kinds you do not know. The schemas reject unknown
  properties because hostfacts tests its own output with them; a consumer
  that validated `data` the same way would break when a property is added.
- Within a `kind_version`, properties are only added. Removing or renaming
  one, or changing what it means, raises the `kind_version` of that kind
  alone.

## Other producers

A tool that reports what hostfacts cannot read from the kernel prints records
too, and nothing in hostfacts needs to know it. Every line it prints must
conform to [record.schema.json](record.schema.json). Rules the schema cannot
express:

- The kinds hostfacts prints are hostfacts' alone. A tool prints a kind that
  already exists only when its `data` follows that kind; data of another
  shape gets another kind.
- Hardware is referred to by the identifiers in
  [Joining facts](#joining-facts).
- `per_host` names every property whose values each host has of its own,
  and no other: a reader takes the rest for what hosts may have in common.

Concatenating merges the records of several producers:

```bash
$ cat hostfacts.jsonl raid.jsonl | jq -c 'select(.machine_id == "0123456789abcdef0123456789abcdef")'
```

## Joining facts

Records of one host share `machine_id`. Within them, these properties identify
hardware, so the consumer can join facts with each other and with the records
of other producers. hostfacts does not join anything itself.

- `address` of a PCI device, referred to by `pci_address` on NICs and
  `pci_addresses` on disks
- `serial` and `wwid` on disks
- `mac_address` on NICs, or `permanent_mac_address` on bond slaves
- `locator` on memory modules

## Kernel interfaces

hostfacts reads sysfs the way the kernel's
`Documentation/admin-guide/sysfs-rules.rst` prescribes: a parent device is
found by walking up `/sys/devices` and matching its subsystem, never through
the `device` link or a position in the path.

Some of the attributes it reads are `testing` rather than `stable` in the
kernel's `Documentation/ABI`, or not documented there at all; they were
checked against the Linux 7.4 development tree of 2026-11-30.

IP addresses are read over rtnetlink (`RTM_GETADDR`), not procfs or sysfs:
neither holds an interface's IPv4 addresses. They are listed for every
interface, the bonds, bridges, VLANs and loopback included, apart from the
NICs: a server's address is usually on its bond or VLAN, not on a NIC.

## License

This project is licensed under the [MIT License](./LICENSE).

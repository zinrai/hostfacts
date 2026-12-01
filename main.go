package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

const usage = "usage: hostfacts [-timeout DURATION] | hostfacts -version"

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	// A default, not a required flag: the timeout decides only when to give
	// up on a blocked sysfs read, never what a healthy run prints, so the
	// operator has nothing to decide. A healthy run takes tens of
	// milliseconds.
	timeout := flag.Duration("timeout", 10*time.Second, "how long to wait for all collectors")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if flag.NArg() > 0 {
		return fmt.Errorf("unexpected arguments %q; %s", flag.Args(), usage)
	}
	if *showVersion {
		printVersion()
		return nil
	}
	if *timeout <= 0 {
		return fmt.Errorf("-timeout must be positive; %s", usage)
	}
	// Root, not best effort: as non-root, serials and the SMBIOS table read
	// as missing, and the output would look like absent hardware.
	if os.Geteuid() != 0 {
		return errors.New("must run as root")
	}

	records, err := collect(version, "/", *timeout)
	if err != nil {
		return err
	}
	// Printed only now, after every collector succeeded: a run cut short
	// would otherwise leave lines that look like a complete host.
	return printRecords(os.Stdout, records)
}

func printRecords(w io.Writer, records []record) error {
	enc := json.NewEncoder(w)
	// No HTML escaping: it would print "R&D" as "R\u0026D", valid JSON that
	// grep no longer finds.
	enc.SetEscapeHTML(false)
	for _, r := range records {
		if err := enc.Encode(r); err != nil {
			return err
		}
	}
	return nil
}

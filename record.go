package main

import (
	"encoding/json"
	"io"
)

// record is one line of output: one kind of facts about one host, complete
// in itself, so that the lines of several producers can be concatenated.
type record struct {
	Kind            string `json:"kind"`
	KindVersion     int    `json:"kind_version"`
	Host            string `json:"host"`
	MachineID       string `json:"machine_id"`
	GeneratedAt     string `json:"generated_at"`
	Producer        string `json:"producer"`
	ProducerVersion string `json:"producer_version"`
	// PerHost names the properties in Data whose values every host has of
	// its own. A reader of many hosts' records is told, not left to find
	// out: it would have to compare the values of every host.
	PerHost []string `json:"per_host,omitempty"`
	Data    any      `json:"data"`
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

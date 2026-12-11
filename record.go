package main

import (
	"encoding/json"
	"io"

	"github.com/zinrai/facts-record"
)

func printRecords(w io.Writer, records []record.Record) error {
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

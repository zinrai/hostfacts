package main

import (
	"bytes"
	"testing"

	"github.com/zinrai/facts-record"
)

func TestRecordsArePrintedOnePerLineAsWritten(t *testing.T) {
	records := []record.Record{
		{Kind: "os", Data: map[string]string{"pretty_name": "R&D <lab> Linux"}},
		{Kind: "dmi", Data: map[string]string{}},
	}

	var out bytes.Buffer
	if err := printRecords(&out, records); err != nil {
		t.Fatal(err)
	}
	if bytes.Count(out.Bytes(), []byte("\n")) != 2 || !bytes.Contains(out.Bytes(), []byte("R&D <lab> Linux")) {
		t.Errorf("output = %q, want two lines with R&D <lab> Linux unescaped", out.String())
	}
}

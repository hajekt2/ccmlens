package exstream

import (
	"strings"
	"testing"
)

// A spool that cannot take the answer says so at both places it can fail: Add
// while the walk hands matches out, and Finish before the answer starts.
//
// The spool's file is closed underneath it, which is what a temporary directory
// with no room left does to the write the spool makes. The bytes an item carries
// decide the place: an item larger than the spool's buffer is written to the file
// during Add, and a small one waits in the buffer until Finish flushes it.
func TestContentItemSpoolReportsWriteAndFlushFailure(t *testing.T) {
	for _, subject := range []struct {
		name    string
		text    string
		failsIn string
	}{
		{name: "a write larger than the buffer", text: strings.Repeat("word ", 400<<10/5), failsIn: "Add"},
		{name: "a buffered write", text: "short item", failsIn: "Finish"},
	} {
		subject := subject
		t.Run(subject.name, func(t *testing.T) {
			spool, err := NewContentItemSpool()
			if err != nil {
				t.Fatalf("start spool: %v", err)
			}
			defer spool.Close()
			if err := spool.file.Close(); err != nil {
				t.Fatalf("close the spool's file underneath it: %v", err)
			}
			add := spool.Add(ContentTextItem{Fragment: ContentTextFragment{Text: subject.text}})
			if subject.failsIn == "Add" {
				if add == nil {
					t.Fatalf("Add of a %d byte item over a spool that cannot write returned no error", len(subject.text))
				}
				return
			}
			if add != nil {
				t.Fatalf("Add of a buffered item: %v", add)
			}
			if err := spool.Finish(); err == nil {
				t.Fatalf("Finish over a spool that cannot write returned no error")
			}
		})
	}
}

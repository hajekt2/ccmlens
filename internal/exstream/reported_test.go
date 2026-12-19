package exstream

import (
	"encoding/json"
	"testing"
)

func TestReportedPreservesDecodedZeroValues(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		value any
		want  string
	}{
		{name: "false", value: ReportedDecoded(false), want: `{"value":false,"status":"decoded"}`},
		{name: "zero", value: ReportedDecoded(int64(0)), want: `{"value":0,"status":"decoded"}`},
		{name: "empty", value: ReportedDecoded(""), want: `{"value":"","status":"decoded"}`},
		{name: "unknown", value: ReportedUnknown[string]("not established"), want: `{"status":"unknown","reason":"not established"}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := json.Marshal(test.value)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != test.want {
				t.Fatalf("JSON = %s, want %s", got, test.want)
			}
		})
	}
}

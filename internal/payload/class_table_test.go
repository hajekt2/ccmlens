package payload

import "testing"

func TestTableCellFrameSelectorMapsLegacyBinaryValues(t *testing.T) {
	tests := []struct {
		selector int32
		style    int32
	}{
		{1, 4},
		{2, 8},
		{3, 12},
		{4, 15},
		{5, 1},
		{6, 2},
		{7, 3},
		{0, 0},
		{8, 0},
		{99, 0},
	}
	for _, test := range tests {
		if got := tableCellFrameStyle(test.selector); got != test.style {
			t.Fatalf("selector %d: got style %d, want %d", test.selector, got, test.style)
		}
	}
}

package rowstore

import (
	"math"
	"testing"
)

// A bit column reads only 0 and 1 as a state. An unsigned value above the signed
// range must not wrap to a small negative number and read as set.
func TestBitStateRefusesUnsignedValuesAboveTheSignedRange(t *testing.T) {
	cases := map[string]struct {
		raw  any
		want BoolState
		ok   bool
	}{
		"uint64 one":          {uint64(1), BoolTrue, true},
		"uint64 zero":         {uint64(0), BoolFalse, true},
		"uint64 max":          {uint64(math.MaxUint64), BoolNull, false},
		"uint64 just above":   {uint64(math.MaxInt64) + 1, BoolNull, false},
		"uint max":            {uint(math.MaxUint), BoolNull, false},
		"uint64 signed limit": {uint64(math.MaxInt64), BoolNull, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, ok := BitState(tc.raw)
			if got != tc.want || ok != tc.ok {
				t.Errorf("BitState(%v) = %v, %v; want %v, %v", tc.raw, got, ok, tc.want, tc.ok)
			}
		})
	}
}

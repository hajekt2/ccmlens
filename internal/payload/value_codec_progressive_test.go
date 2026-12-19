package payload

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestValueCodecProgressiveListBounds(t *testing.T) {
	for _, visit := range []bool{false, true} {
		class := &codecClass{base: 100, versions: ClassVersion{Supported: 100}, fields: []codecField{
			pvScalar("count"), {name: "items", kind: codecList, count: "count", minBytes: 8, progressive: true, fields: []codecField{pvScalar("a"), pvScalar("b")}},
		}}
		compileCodecWordPlan(class)
		wire := make([]byte, 12)
		binary.LittleEndian.PutUint32(wire, 100)
		binary.LittleEndian.PutUint32(wire[4:], 0x7fffffff)
		binary.LittleEndian.PutUint32(wire[8:], 73)
		c := New(wire)
		var visitor codecVisitor
		items := 0
		if visit {
			visitor = func(_ string, _ *codecField, _ codecProjectionValue, listItem bool) {
				if listItem {
					items++
				}
			}
		}
		v := decodeCodecMode(c, class, 0, true, visitor, "")
		list := v.field("items")
		if !errors.Is(c.Err(), ErrShort) || list == nil || len(list.children) != 1 || cap(list.children) > 2 || list.children[0].u32("a") != 73 {
			t.Fatalf("progressive decode visit=%t: error=%v list=%+v", visit, c.Err(), list)
		}
		if visit && items != 1 {
			t.Fatalf("visited %d items", items)
		}
	}
}

func TestValueCodecCombinedByteBudget(t *testing.T) {
	class := &codecClass{base: 100, versions: ClassVersion{Supported: 100}, fields: []codecField{
		pvScalar("words"), pvScalar("pairs"),
		{name: "items", kind: codecList, fixedCount: 1, remainingCounts: []codecByteRequirement{{name: "words", bytes: 4}, {name: "pairs", bytes: 8}}, fields: []codecField{pvScalar("word")}},
	}}
	compileCodecWordPlan(class)
	wire := make([]byte, 23)
	binary.LittleEndian.PutUint32(wire, 100)
	binary.LittleEndian.PutUint32(wire[4:], 1)
	binary.LittleEndian.PutUint32(wire[8:], 1)
	for _, retain := range []bool{true, false} {
		c := New(wire)
		_ = decodeCodecMode(c, class, 0, retain, nil, "")
		if !errors.Is(c.Err(), ErrMismatch) || c.At() != 12 {
			t.Fatalf("aggregate budget retain=%t: %v at %d", retain, c.Err(), c.At())
		}
	}
}

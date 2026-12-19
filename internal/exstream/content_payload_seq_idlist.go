package exstream

import "github.com/hajekt2/ccmlens/internal/payload"

func init() {
	registerSequentialAdapter(int64(payload.ComponentTypeIdList), adaptIDList)
}

// The family adapter for a component identifier list, COMPTYPE 12.
//
// The class is the whole family: the group record's derived section is a
// version of -102, a count, that many words, and the terminator, in twenty to
// seventy-two bytes, and the sequential reader consumes every member exactly.
//
// # What the family reports
//
// The header is the same 0xffffff48 drawing-object header used by the other
// component types; this is a decoder for the family. A payload the sequential
// classes consumed to the last byte is one this package read whole. A payload they
// could not consume never reaches this adapter and keeps its unknown result.
//
// # Why the identifiers are not resolved to names
//
// They are COMPONENT identifiers and this decoder reads one payload at a time
// with no repository handle, so resolving them here is not possible and would
// not belong here if it were. A caller that wants the names has the OIs and the
// COMPONENT table.
func adaptIDList(got payload.Component, a *sequentialDecode) {
	if got.Group == nil {
		return
	}
	ois := make([]int64, 0, len(got.Group.Members))
	for _, member := range got.Group.Members {
		ois = append(ois, int64(member))
	}
	a.ownComponentOIs(&a.result.ComponentOIs, ois)
	a.ownString(&a.result.Status, "decoded", true)
	a.ownString(&a.result.Format, "exstream-component-0xffffff48-id-list", true)
	a.result.Reason = ""
	a.result.RejectionReason = ""
}

// ownComponentOIs takes the identifier list. It is a thin wrapper over ownSlice
// so that the list is compared and rendered the way every other list field is.
func (a *sequentialDecode) ownComponentOIs(target *[]int64, value []int64) {
	ownSlice(target, value)
}

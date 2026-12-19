package exstream

import (
	"fmt"
	"reflect"
	"sort"
)

// The composed stream: what a page draws, in the order it draws it.
//
// # The question, and why the repository has to answer it separately
//
// A repository stores the authored design. A page's own wording is in its own
// COMPONENT rows, and the wording it reuses is in library components it places
// by reference. A compiled package stores the composition instead: it flattens
// every placed component into the drawing tree of the page that placed it, and
// a library component has no class in the container at all. So the two sources
// can only be compared on a page's wording if the repository reconstructs the
// composition - otherwise a wording change confined to a component is invisible
// to a diff, which is most of the wording on a reused page.
//
// # The rule
//
// The rule is three edges: sequence, placement and containment.
//
// Sequence. An owner's rows compose in COMPONENT (LANGUAGE_OI, SEQ_NUM) order.
// Language records compose in ascending order with the owner's own rows
// interleaved among the components at their own sequence numbers.
//
// Placement. A COMPTYPE 19 row draws the library component its LIBCOMP_OI names,
// at that row's own place rather than after everything the owner authored.
//
// Containment. A COMPONENT list is flat and the drawing tree is not: a page that
// inlines its components rather than referencing them lists the containers first
// and their children after, with nothing in the table saying which belongs to
// which. The edge is in the payloads - a table cell, a component-group member
// and a text component each declare the ref id of every component they draw -
// so a row whose ref id another row claims is that row's child and composes
// inside it.
//
// Table cells add one ordering detail: an embedded text-bearing child enters
// at its serialized cell stream position, because it can be interleaved with
// the parent's own cell bodies. The same walk resolves a paragraph's root
// text-object slots: its flat COMPONENT rows are children of that authored tree,
// not independent boxes in SEQ_NUM order. The canonical projection attaches
// that tree to text, whereas a page's reconstructed stream uses composed_text.
//
// # What is not the rule
//
// A logical cell's contained refs are not a composition edge. The grid-layout
// containers at the end of a page's component list name most of the same rows,
// and composing in their order puts the page's first table last. They are a
// layout overlay on a composition that is already ordered.
//
// # Failing closed
//
// A stream this build cannot prove is not published. Every named condition
// below leaves the owner with no composed stream and a reason, because a
// composed stream in the wrong order reports differences no designer made,
// which is worse than one that says it could not be established.

// ApplicationSnapshotComposedText is one owner's ordered drawing stream, or the
// reason there is none. Its name also covers paragraph drawing trees, which the canonical state publishes as authored text.
//
// Order names the owner's drawn text by reference: it lists, in drawing order,
// the text_items entry number each drawn fragment is. The composed stream
// is therefore carried once, in text_items, and a
// reader of a composed stream reads the wording of one drawn fragment with
// text_items[order-1]. A repeat is a repeat of one entry, which is what the
// composition draws when a page places one component twice.
//
// Owner is the owner's own location with the library chain removed, so the
// stream attaches to that owner rather than to the last placed component.
type ApplicationSnapshotComposedText struct {
	Owner ContentTextLocation `json:"owner"`
	// Order and OrderReason are exclusive: an entry either names the entries it
	// draws or states why this build could not establish the order.
	Order       []int64 `json:"order,omitempty"`
	OrderReason string  `json:"order_reason,omitempty"`
}

// textItemsByOrder indexes one snapshot's wording by the entry number a composed
// stream names, so a reader of a composed stream resolves a drawn fragment
// through the one copy the snapshot carries.
func textItemsByOrder(items []ContentTextItem) map[int64]ContentTextItem {
	byOrder := make(map[int64]ContentTextItem, len(items))
	for _, item := range items {
		byOrder[item.Order] = item
	}
	return byOrder
}

// composedRow is one COMPONENT row as the composition sees it.
type composedRow struct {
	languageOI     int64
	seq            int64
	componentType  int64
	status         string
	refID          int64
	children       []contentDrawnChild
	childrenReason string
	fragments      []ContentTextFragment
	// textOrders names the text_items entry of each fragment above, in the same
	// position, so the composed stream publishes a reference rather than a
	// second copy of the wording.
	textOrders []int64
}

// drawingEqual reports whether two visits of one physical row draw the same
// thing. The text_items entry numbers are not part of it: a row reached again
// through another section is the same drawing, and the entry its first visit
// named is the one the stream publishes.
func (r composedRow) drawingEqual(other composedRow) bool {
	r.textOrders, other.textOrders = nil, nil
	return reflect.DeepEqual(r, other)
}

// composedContainer is one drawing container instance: the page itself, or one
// placement of one library component reached through it.
//
// It is one per placement rather than one per component because a page may place
// the same component twice and each placement composes at its own sequence.
type composedContainer struct {
	rows       []composedRow
	rowIndices map[contentPayloadRowKey]int
	reason     string
	// parent is the container that places this one, and placedAt is the
	// COMPTYPE 19 row that does it. Both are empty for the owner itself.
	parent   string
	placedAt contentPlacement
}

// composedOwner accumulates every container the walk reached under one
// composing owner.
type composedOwner struct {
	location   ContentTextLocation
	containers map[string]*composedContainer
	order      []string
	// Ordinary paragraph boxes preserve their authored language/layout records.
	// Only drawing edges (including unread edges) or tables require a tree.
	paragraphDrawing bool
}

type contentComposedBuilder struct {
	owners      map[string]*composedOwner
	keys        []string
	unplaceable map[string]bool
	cyclic      map[string]bool
}

func newContentComposedBuilder() *contentComposedBuilder {
	return &contentComposedBuilder{
		owners: map[string]*composedOwner{}, unplaceable: map[string]bool{}, cyclic: map[string]bool{},
	}
}

// composedOwnerKey names the owner of an ordered drawing tree. Pages place
// components; paragraphs store a root text object and separately stored children
// named by its slots. Both use the same ref/language walk. The projection keeps
// a paragraph's tree as authored text, not as a page composition.
func composedOwnerKey(location ContentTextLocation) (string, ContentTextLocation, bool) {
	if location.Paragraph != nil && location.Paragraph.OI != 0 {
		owner := location
		owner.Libraries = nil
		owner.OwnerKind = "paragraph"
		return fmt.Sprintf("paragraph|%d", location.Paragraph.OI), owner, true
	}
	if location.Page == nil || location.Page.OI == 0 {
		return "", ContentTextLocation{}, false
	}
	kind := location.OwnerKind
	if len(location.Libraries) > 0 {
		// A row reached through a library keeps the placing owner's kind, which
		// the walk overwrote when it descended.
		kind = "page"
		if location.Document == nil {
			kind = "view_page"
		}
	}
	owner := location
	owner.Libraries = nil
	owner.OwnerKind = kind
	return fmt.Sprintf("%s|%d", kind, location.Page.OI), owner, true
}

// composedContainerKey names one container instance under an owner: the empty
// string for the owner's own rows, and one segment per library placement above
// it otherwise. The placement rather than the component identifies the segment,
// so two placements of one component are two containers.
func composedContainerKey(placements []contentPlacement, libraries []ContentObjectLocation) string {
	key := ""
	for index, library := range libraries {
		if index >= len(placements) {
			return key
		}
		key += fmt.Sprintf("/%d@%d:%d", library.OI, placements[index].LanguageOI, placements[index].Seq)
	}
	return key
}

// add records one visited row against the owner that composes it, with the
// text_items entry number of each fragment the row draws.
func (b *contentComposedBuilder) add(row contentPayloadRow, decoded decodedContentTextRow, textOrders []int64) {
	key, location, ok := composedOwnerKey(row.Location)
	if !ok {
		return
	}
	if len(row.Placements) != len(row.Location.Libraries) {
		// The walk reached a library without saying where it is placed.
		// Recording it as an owner-wide failure keeps a walk from publishing a stream with a component in it whose
		// position is unknown.
		b.unplaceable[key] = true
	}
	owner := b.owner(key, location)
	if row.ComponentType == 5 || len(decoded.children) != 0 || decoded.childrenReason != "" || len(row.Placements) != 0 || len(row.Location.Libraries) != 0 {
		owner.paragraphDrawing = true
	}
	containerKey := composedContainerKey(row.Placements, row.Location.Libraries)
	container, known := owner.containers[containerKey]
	if !known {
		container = &composedContainer{}
		if depth := len(row.Placements); depth > 0 && depth == len(row.Location.Libraries) {
			container.parent = composedContainerKey(row.Placements[:depth-1], row.Location.Libraries[:depth-1])
			container.placedAt = row.Placements[depth-1]
		}
		owner.containers[containerKey] = container
		owner.order = append(owner.order, containerKey)
	}
	next := composedRow{
		languageOI:     row.LanguageOI,
		seq:            row.ComponentSeq,
		componentType:  row.ComponentType,
		status:         decoded.status,
		refID:          decoded.refID,
		children:       decoded.children,
		childrenReason: decoded.childrenReason,
		fragments:      decoded.fragments,
		textOrders:     textOrders,
	}
	if container.rowIndices == nil {
		container.rowIndices = map[contentPayloadRowKey]int{}
	}
	rowKey := row.key()
	if index, repeated := container.rowIndices[rowKey]; repeated {
		// Reusing an owner through another section or document visits the
		// same stored row again. It is not a second drawing placement inside
		// this tree. Library placements already have distinct containers.
		if !container.rows[index].drawingEqual(next) {
			container.reason = composedConflictingRowReason
		}
		return
	}
	container.rowIndices[rowKey] = len(container.rows)
	container.rows = append(container.rows, next)
}

// cycle records a cyclic library-placement chain against the composing owner.
// It is separate from add because the closing COMPTYPE 19 row is a placement
// edge, not a payload row, and feeding it through payload decoding would invent
// a decode failure and corrupt the physical-row accounting.
func (b *contentComposedBuilder) cycle(location ContentTextLocation) {
	key, ownerLocation, ok := composedOwnerKey(location)
	if !ok {
		return
	}
	b.owner(key, ownerLocation).paragraphDrawing = true
	b.cyclic[key] = true
}

func (b *contentComposedBuilder) owner(key string, location ContentTextLocation) *composedOwner {
	owner, known := b.owners[key]
	if known {
		return owner
	}
	owner = &composedOwner{location: location, containers: map[string]*composedContainer{}}
	b.owners[key] = owner
	b.keys = append(b.keys, key)
	return owner
}

// composedTextItems returns every owner's composed stream, in first-seen order.
func (b *contentComposedBuilder) composedTextItems() []ApplicationSnapshotComposedText {
	result := make([]ApplicationSnapshotComposedText, 0, len(b.keys))
	for _, key := range b.keys {
		owner := b.owners[key]
		if owner.location.Paragraph != nil && !owner.paragraphDrawing {
			// Do not replace no-edge paragraphs with a collapsed drawing stream.
			continue
		}
		entry := ApplicationSnapshotComposedText{Owner: owner.location}
		walk := &composedWalk{owner: owner, visiting: map[string]bool{}}
		if b.unplaceable[key] {
			walk.fail(composedMissingPlacementReason)
		}
		if b.cyclic[key] {
			walk.fail(composedCycleReason)
		}
		walk.container("")
		if walk.reason != "" {
			entry.OrderReason = walk.reason
		} else if len(walk.orders) > 0 {
			entry.Order = walk.orders
		}
		result = append(result, entry)
	}
	return result
}

// composedWalk emits one owner's containers in composition order, or records the
// first reason it could not. Its orders name the text_items entry of each drawn
// fragment, in drawing order: that list is the published stream, and the wording
// itself stays in text_items.
type composedWalk struct {
	owner    *composedOwner
	orders   []int64
	visiting map[string]bool
	reason   string
}

func (w *composedWalk) fail(reason string) {
	if w.reason == "" {
		w.reason = reason
	}
}

// container emits one container instance: its rows in (language, sequence)
// order with each row's drawn children spliced in after it, and each COMPTYPE 19
// placement replaced by the stream of the component it names.
func (w *composedWalk) container(key string) {
	if w.reason != "" {
		return
	}
	container, known := w.owner.containers[key]
	if !known {
		if key != "" {
			// A placement whose component the walk never reached. It is an
			// absence of a read rather than of wording, so the whole stream is
			// withheld.
			w.fail(composedMissingContainerReason)
			return
		}
		// The owner itself authored no payload row of its own. An owner with only
		// COMPTYPE 19 placements and logical cells composes exactly what it places and
		// its own container is empty rather than missing.
		container = &composedContainer{}
	}
	if container.reason != "" {
		w.fail(container.reason)
		return
	}
	if w.visiting[key] {
		w.fail(composedCycleReason)
		return
	}
	w.visiting[key] = true
	defer delete(w.visiting, key)

	// Ref ids are scoped to a language record, not to the owner. The same ref id
	// can appear in a page's language records, so a container resolves the children
	// it draws among the rows of its own language and a repeat across languages is
	// three components rather than one ambiguity.
	byRefID := map[composedRefKey]int{}
	claimed := map[composedRefKey]bool{}
	for index, row := range container.rows {
		if row.childrenReason != "" {
			w.fail(row.childrenReason)
			return
		}
		if !contentRowDecoded(row.status) {
			w.fail(composedUndecodedRowReason)
			return
		}
		if row.refID == 0 {
			continue
		}
		key := composedRefKey{languageOI: row.languageOI, refID: row.refID}
		if _, duplicate := byRefID[key]; duplicate {
			w.fail(composedAmbiguousRefReason)
			return
		}
		byRefID[key] = index
	}
	for _, row := range container.rows {
		for _, child := range row.children {
			key := composedRefKey{languageOI: row.languageOI, refID: child.RefID}
			if _, ok := byRefID[key]; !ok {
				if composedTextBearingTypes[child.ComponentType] {
					w.fail(composedUnresolvedChildReason)
					return
				}
				// A component of a type the content walk never loads. That set
				// is this build's standing statement about which component types
				// carry wording - it is the same set every owner's own text is
				// read from - so a child outside it draws nothing to compose and
				// its absence from the rows is not a gap. Images and message frames
				// are examples: a message frame holds a message at compose time and no
				// authored wording of its own.
				continue
			}
			if claimed[key] {
				w.fail(composedAmbiguousRefReason)
				return
			}
			claimed[key] = true
		}
	}

	// A container's own rows and the components it places are one sequence, not
	// two: a page draws its own table at sequence 10 between the components it
	// places at 9 and 12, and SEQ_NUM is unique within a language record, so the
	// merge is total.
	type entry struct {
		languageOI int64
		seq        int64
		rowIndex   int
		placed     string
	}
	var entries []entry
	for index, row := range container.rows {
		if row.refID != 0 && claimed[composedRefKey{languageOI: row.languageOI, refID: row.refID}] {
			continue
		}
		entries = append(entries, entry{languageOI: row.languageOI, seq: row.seq, rowIndex: index})
	}
	for _, childKey := range w.owner.order {
		child := w.owner.containers[childKey]
		if child.parent != key || childKey == key {
			continue
		}
		entries = append(entries, entry{
			languageOI: child.placedAt.LanguageOI, seq: child.placedAt.Seq, rowIndex: -1, placed: childKey,
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].languageOI != entries[j].languageOI {
			return entries[i].languageOI < entries[j].languageOI
		}
		return entries[i].seq < entries[j].seq
	})
	for _, item := range entries {
		if item.rowIndex < 0 {
			w.container(item.placed)
		} else {
			w.row(container, byRefID, item.rowIndex, 0)
		}
		if w.reason != "" {
			return
		}
	}
}

// row emits one row and then the children it declares, in the order it declares
// them. Depth bounds a tree the payloads could describe as arbitrarily deep.
func (w *composedWalk) row(container *composedContainer, byRefID map[composedRefKey]int, index, depth int) {
	if w.reason != "" {
		return
	}
	if depth > composedMaxDepth {
		w.fail(composedCycleReason)
		return
	}
	row := container.rows[index]
	// A COMPTYPE 37 component group is a drawing container. When it declares a
	// child edge, those children are what the composition writes and its own
	// member bodies are member/template metadata: emitting both added text that is
	// absent from a freshly built package and then emitted the drawn children
	// again. A group that declares no child edge draws its members and nothing
	// else - the members are text flows with no drawing beneath them - so its
	// decoded bodies are the group's wording and the composed stream carries
	// them.
	collectOwnFragments := row.componentType != 37 || len(row.children) == 0
	emitFragment := func(position int) {
		if position >= len(row.textOrders) {
			w.fail(composedMissingTextOrderReason)
			return
		}
		w.orders = append(w.orders, row.textOrders[position])
	}
	emitChild := func(child contentDrawnChild) {
		childIndex, ok := byRefID[composedRefKey{languageOI: row.languageOI, refID: child.RefID}]
		if !ok {
			return
		}
		w.row(container, byRefID, childIndex, depth+1)
	}

	if collectOwnFragments {
		childrenByTableCell := map[int64][]contentDrawnChild{}
		for _, child := range row.children {
			if child.TableCellStreamOrdinal > 0 {
				childrenByTableCell[child.TableCellStreamOrdinal] = append(childrenByTableCell[child.TableCellStreamOrdinal], child)
			}
		}
		// A table serializes its cells as one stream. A nested text frame
		// belongs at the cell that embeds it, not after every direct cell body.
		// Keeping that anchor is what lets a table reproduce the package/DXF
		// order for pages whose headings are embedded before later table cells.
		if row.componentType == 5 && len(childrenByTableCell) > 0 {
			for ordinal := range childrenByTableCell {
				if ordinal < 1 || ordinal > int64(len(row.fragments)) {
					w.fail(composedMissingTableCellOrderReason)
					return
				}
			}
			for index := range row.fragments {
				emitFragment(index)
				for _, child := range childrenByTableCell[int64(index+1)] {
					emitChild(child)
					if w.reason != "" {
						return
					}
				}
			}
		} else {
			for position := range row.fragments {
				emitFragment(position)
			}
		}
	}
	for _, child := range row.children {
		if child.TableCellStreamOrdinal > 0 {
			continue
		}
		emitChild(child)
		if w.reason != "" {
			return
		}
	}
}

// composedRefKey is one component's identity within an owner: its ref id and
// the language record it belongs to.
type composedRefKey struct {
	languageOI int64
	refID      int64
}

// composedTextBearingTypes is the COMPTYPE set the content walk loads, which is
// the set whose payloads this build reads wording from: 5 block, 14 text-frame,
// 15 paragraph body and 37 component group. It is written here so that the
// composed stream fails closed on exactly the children whose absence would cost
// it wording, and stays silent about the images and message frames it would
// have nothing to compose from anyway. See loadContentOwnerRows, which is where
// the set is applied to the read.
var composedTextBearingTypes = map[int64]bool{5: true, 14: true, 15: true, 37: true}

// composedMaxDepth bounds the drawing tree. The deepest chain a drawing tree
// supports is four - block, text frame, table, image - and a payload that
// described a deeper one than this would be describing a defect.
const composedMaxDepth = 32

const composedMissingPlacementReason = "a library component this owner reaches arrived without the COMPTYPE 19 row " +
	"that places it, so where its wording is drawn in the composition is not established"

const composedMissingContainerReason = "a library component this owner places was not reached by the content walk, " +
	"so the composed stream would be missing the wording drawn at that placement"

const composedCycleReason = "the drawing tree this owner's payloads describe does not terminate, " +
	"so the composition order cannot be established"

const composedUndecodedRowReason = "a component payload of this owner did not decode, and an unread payload " +
	"holds both wording and the identities of the components it draws, so neither the content " +
	"nor the order of the composed stream can be established"

const composedAmbiguousRefReason = "two components of this owner claim the same ref id, so which one a container " +
	"draws is not established and the composed stream would place wording by a guess"

const composedConflictingRowReason = "the same physical payload row was visited with contradictory drawing data, so the owner stream cannot be established"

const composedUnreadChildReason = "an embedded-object slot envelope was not decoded, so the drawing order cannot be established"

const composedMissingTableCellOrderReason = "a table child has no matching serialized cell stream position, " +
	"so the composed stream cannot place its wording without a guess"

const composedUnresolvedChildReason = "a container of this owner draws a component whose payload this walk did not " +
	"read, so the composed stream would omit that component's wording and everything drawn inside it"

const composedMissingTextOrderReason = "a drawn fragment carries no text_items entry, so the composed stream " +
	"cannot name the wording it draws"

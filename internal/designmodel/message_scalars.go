package designmodel

import "github.com/hajekt2/ccmlens/internal/rowstore"

// MessageScalars interprets a MESSAGE row without treating a projection as a
// complete row. MESSAGE hosts pages and paragraphs in one OI/version space.
// Omitted fields, NULL, empty text, unknown codes and opaque bytes stay
// distinct. MSGPAGETYPE and USE_FOR_CBD_ONLY are bound separately from CONTENT
// and owned relations.
type MessageScalars struct{ stored rowstore.Row }

func InterpretMessage(row rowstore.Row) MessageScalars             { return MessageScalars{stored: cloneRow(row)} }
func (message MessageScalars) StoredFields() rowstore.Row          { return cloneRow(message.stored) }
func (message MessageScalars) Stored(column string) rowstore.Value { return message.stored[column] }
func (message MessageScalars) Text(column string) string {
	return scalarReadText(message.Stored(column))
}

// EffectiveUseForContainerDesigns supplies boolean read semantics while keeping
// the catalog SmallInt storage, including Access true (-1), unchanged.
func (message MessageScalars) EffectiveUseForContainerDesigns() bool {
	code, ok := message.Stored("USE_FOR_CBD_ONLY").Int16()
	return ok && (code == 1 || code == -1)
}

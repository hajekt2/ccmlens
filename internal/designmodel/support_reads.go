package designmodel

import (
	"context"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// supportHeader owns stored facts and their physical order, including unknown columns.
type supportHeader struct {
	fields  rowstore.PhysicalRow
	columns []string
}

func (header supportHeader) ReadFields() rowstore.PhysicalRow { return clonePhysicalRow(header.fields) }
func (header supportHeader) Columns() []string                { return append([]string(nil), header.columns...) }

type FormFieldHeader struct{ supportHeader }
type EditablePropertyHeader struct{ supportHeader }
type HyperlinkAnchorHeader struct{ supportHeader }
type ContentVariableHeader struct{ supportHeader }
type UserEncodingHeader struct{ supportHeader }
type CampaignHeader struct{ supportHeader }
type PageTemplateHeader struct{ supportHeader }
type TemplateHeader struct{ supportHeader }
type LiveThemeHeader struct{ supportHeader }
type EmpowerSettingsHeader struct{ supportHeader }

func (model *Model) FormFieldDescription(ctx context.Context, name string, mode VersionMode) (*FormFieldHeader, LoadStats, error) {
	return supportDescription[FormFieldHeader](model, ctx, "FORM_FIELD", name, mode)
}

func (model *Model) EditablePropertyDescription(ctx context.Context, name string, mode VersionMode) (*EditablePropertyHeader, LoadStats, error) {
	return supportDescription[EditablePropertyHeader](model, ctx, "EDITABLE_PROPERTY", name, mode)
}

func (model *Model) HyperlinkAnchorDescription(ctx context.Context, name string, mode VersionMode) (*HyperlinkAnchorHeader, LoadStats, error) {
	return supportDescription[HyperlinkAnchorHeader](model, ctx, "HYPERLINK_ANCHOR", name, mode)
}

func (model *Model) ContentVariableDescription(ctx context.Context, name string, mode VersionMode) (*ContentVariableHeader, LoadStats, error) {
	return supportDescription[ContentVariableHeader](model, ctx, "E_VARIABLE", name, mode)
}

func (model *Model) UserEncodingDescription(ctx context.Context, name string, mode VersionMode) (*UserEncodingHeader, LoadStats, error) {
	return supportDescription[UserEncodingHeader](model, ctx, "USER_ENCODING", name, mode)
}

func (model *Model) CampaignDescription(ctx context.Context, name string, mode VersionMode) (*CampaignHeader, LoadStats, error) {
	return supportDescription[CampaignHeader](model, ctx, "CAMPAIGN", name, mode)
}

func (model *Model) PageTemplateDescription(ctx context.Context, name string, mode VersionMode) (*PageTemplateHeader, LoadStats, error) {
	return supportDescription[PageTemplateHeader](model, ctx, "PAGETEMPLATE", name, mode)
}

func (model *Model) TemplateDescription(ctx context.Context, name string, mode VersionMode) (*TemplateHeader, LoadStats, error) {
	return supportDescription[TemplateHeader](model, ctx, "E_TEMPLATE", name, mode)
}

// LiveThemeDescription and EmpowerSettingsDescription select the settings row the
// selected mode publishes by name or object number. The kind's own describe command
// names one exact OI and VERSION, because its body reads are that version's; these
// two selectors answer the question a listing asks, which object the mode shows, so
// a read that starts from a listing can name the same row the listing published.
func (model *Model) LiveThemeDescription(ctx context.Context, name string, mode VersionMode) (*LiveThemeHeader, LoadStats, error) {
	return supportDescription[LiveThemeHeader](model, ctx, "LIVE_THEME", name, mode)
}

func (model *Model) EmpowerSettingsDescription(ctx context.Context, name string, mode VersionMode) (*EmpowerSettingsHeader, LoadStats, error) {
	return supportDescription[EmpowerSettingsHeader](model, ctx, "EMPOWER_SETTINGS", name, mode)
}

func supportDescription[T interface{ ~struct{ supportHeader } }](model *Model, ctx context.Context, table, name string, mode VersionMode) (*T, LoadStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, LoadStats{}, err
	}
	// strconv.ParseInt saturates on overflow, so an overflowing number stays a
	// nonzero OI.
	field, value := "NAME", any(name)
	if oi, _ := strconv.ParseInt(strings.TrimSpace(name), 10, 64); oi != 0 {
		field, value = "OI", oi
	}
	// Named and support lookups treat every mode except approved as latest.
	var row rowstore.PhysicalRow
	var columns []string
	var n uint64
	var err error
	if table == "USER_ENCODING" {
		row, columns, n, err = model.store.ReadUserEncodingDescription(ctx, field, value, mode == ModeApproved)
	} else {
		row, columns, n, err = model.store.ReadOrderedDescription(ctx, table, field, value, mode == ModeApproved)
	}
	stats := LoadStats{Batches: 1, Statements: n}
	if err != nil || row == nil {
		return nil, stats, err
	}
	stats.RowsRead, stats.RowsReturned = 1, 1
	header := T(struct{ supportHeader }{supportHeader{fields: clonePhysicalRow(row), columns: columns}})
	return &header, stats, nil
}

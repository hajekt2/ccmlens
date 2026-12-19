package designmodel

import (
	"context"
	"fmt"
	"sort"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// InteractiveSettings is an exact stored owner history, not effective settings.
// No fetch defaults, font clearing or bit labels apply. It is not a public DTO.
type InteractiveSettings struct {
	Header
	EditFonts, UserAddedFonts, SecurityLevel                rowstore.Value
	DefaultThemeOI, DefaultUIOI, KeyOI, RecipientDataFileOI rowstore.Value
	Events                                                  []SettingsEvent
	Files                                                   []SettingsFile
	Uploads                                                 []SettingsUpload
	Resources                                               []SettingsResource
	Fonts                                                   []SettingsFont
	Groups                                                  []SettingsGroup
	LocalFonts                                              []SettingsLocalFont
}

// SettingsEntry retains the physical sequence, including sparse values. Reading
// an array never renumbers it. Fields also retains unlabelled codes verbatim.
type SettingsEntry struct {
	Table    string
	Owner    ObjectVersion
	Sequence rowstore.Value
	fields   rowstore.Row
}

func (entry SettingsEntry) Fields() rowstore.Row { return cloneRow(entry.fields) }

type SettingsEvent struct {
	SettingsEntry
	FunctionOI, EventType rowstore.Value
}

type SettingsFile struct {
	SettingsEntry
	DataFileOI, RequiredPath, IOTimeMask, Caption, Tooltip, EnableVariableOI rowstore.Value
}

type SettingsUpload struct {
	SettingsEntry
	DataFileOI, Description, Extensions rowstore.Value
}

// SettingsResource names one stored reference of a settings array and the
// table it points at. Reference OI does not encode a selected version.
type SettingsResource struct {
	SettingsEntry
	TargetTable string
	ReferenceOI rowstore.Value
}

type SettingsFont struct {
	SettingsEntry
	FontOI, LanguageOI, Angle, Color, ColorType rowstore.Value
}

type SettingsGroup struct {
	SettingsEntry
	GroupOI, AccessType, DefaultThemeOI, DefaultUIOI rowstore.Value
}

// SettingsLocalFont has a face name, not a FONT foreign key.
type SettingsLocalFont struct {
	SettingsEntry
	Face, PointSize10X, Restricted                         rowstore.Value
	CanNormal, CanBold, CanItalic, CanStrike, CanUnderline rowstore.Value
}

// LoadInteractiveSettings reads one exact owner and all twelve catalog-owned
// arrays. A missing owner is an error, never a manufactured empty settings row.
// On SQL Server the projected reader serves no complete rows, so this read is
// refused there.
func (model *Model) LoadInteractiveSettings(ctx context.Context, family string, owner ObjectVersion) (*InteractiveSettings, LoadStats, error) {
	var stats LoadStats
	if err := ctx.Err(); err != nil {
		return nil, stats, err
	}
	prefix := ""
	switch family {
	case "LIVE_SETTINGS":
		prefix = "LDSET"
	case "EMPOWER_SETTINGS":
		prefix = "EMSET"
	default:
		return nil, stats, fmt.Errorf("unsupported interactive settings family %q", family)
	}
	if owner.OI <= 0 || owner.Version <= 0 {
		return nil, stats, fmt.Errorf("settings owner requires positive OI and VERSION")
	}
	tx, err := model.store.Begin(ctx)
	if err != nil {
		return nil, stats, err
	}
	defer tx.Rollback()
	read := func(table string, predicate rowstore.Predicate) ([]rowstore.Row, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rows, truncated, err := tx.ReadWhere(ctx, table, predicate, maxRowsPerBatch)
		stats.Batches++
		stats.Statements = tx.Counters().Statements
		stats.RowsRead += len(rows)
		if err != nil {
			return nil, err
		}
		if truncated {
			return nil, fmt.Errorf("%s exceeds bounded settings row limit %d", table, maxRowsPerBatch)
		}
		definition, ok := model.catalog.Table(table)
		if !ok {
			return nil, fmt.Errorf("unknown settings table %s", table)
		}
		for _, row := range rows {
			if err := validateCompleteImage(definition, row); err != nil {
				return nil, err
			}
		}
		return rows, nil
	}
	// Load the bounded identity history so the header counts every stored
	// version. It is not a latest-version request: children use only the
	// requested pair.
	predicate := rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(owner.OI)}}}
	rows, err := read(family, predicate)
	if err != nil {
		return nil, stats, err
	}
	var selected rowstore.Row
	seenVersions := map[int32]bool{}
	for _, row := range rows {
		version, err := int32FromValue(row["VERSION"])
		if err != nil || version <= 0 || seenVersions[version] {
			return nil, stats, fmt.Errorf("%s has invalid or duplicate VERSION", family)
		}
		seenVersions[version] = true
		if version == owner.Version {
			selected = row
		}
	}
	if selected == nil {
		return nil, stats, fmt.Errorf("%s OI %d VERSION %d: exact settings owner not found", family, owner.OI, owner.Version)
	}
	table, _ := model.catalog.Table(family)
	header, err := newHeader(table, selected, len(rows), false)
	if err != nil {
		return nil, stats, err
	}
	r := header.image
	result := &InteractiveSettings{Header: header, EditFonts: r["EEDITFONTS"], UserAddedFonts: r["EUSERADDEDFONTS"], SecurityLevel: r["ESECURITYLVL"], DefaultThemeOI: r["DEFTHEME_OI"], DefaultUIOI: r["DEFUINTERFACE_OI"], KeyOI: r["DLF_KEY_OI"], RecipientDataFileOI: r["RP_REFDATAFILE_OI"]}
	predicate = rowstore.Predicate{{Column: "OWNER_OI", Values: []rowstore.Value{rowstore.Int32Value(owner.OI)}}, {Column: "OWNER_VERSION", Values: []rowstore.Value{rowstore.Int32Value(owner.Version)}}}
	// These suffixes name catalog owner links.
	for _, suffix := range []string{"_EVENT", "_FILE", "_UPLOAD", "_X_COLORFAM", "_X_FACE", "_X_FONT", "_X_GROUP", "_X_LDTHM", "_X_LDUIN", "_X_LSFONT", "_X_OUTDEV", "_X_STYLESHT"} {
		name := prefix + suffix
		children, err := read(name, predicate)
		if err != nil {
			return nil, stats, fmt.Errorf("read %s: %w", name, err)
		}
		seen := map[int32]bool{}
		for _, child := range children {
			seq, err := int32FromValue(child["SEQ_NUM"])
			if err != nil || seen[seq] {
				return nil, stats, fmt.Errorf("%s has invalid or duplicate SEQ_NUM", name)
			}
			seen[seq] = true
		}
		sort.Slice(children, func(i, j int) bool {
			a, _ := int32FromValue(children[i]["SEQ_NUM"])
			b, _ := int32FromValue(children[j]["SEQ_NUM"])
			return a < b
		})
		for _, child := range children {
			e := SettingsEntry{Table: name, Owner: owner, Sequence: child["SEQ_NUM"], fields: cloneRow(child)}
			switch suffix {
			case "_EVENT":
				result.Events = append(result.Events, SettingsEvent{e, child["REF_OI"], child["EEVENTTYPE"]})
			case "_FILE":
				result.Files = append(result.Files, SettingsFile{e, child["REF_OI"], child["REQPATH"], child["IOTIMEMASK"], child["CAPTION"], child["TOOLTIP"], child["ENABLEVAR_OI"]})
			case "_UPLOAD":
				result.Uploads = append(result.Uploads, SettingsUpload{e, child["REF_OI"], child["DESCRIPTION"], child["EXTENSIONS"]})
			case "_X_FONT":
				result.Fonts = append(result.Fonts, SettingsFont{e, child["REF_OI"], child["LANGUAGE_OI"], child["FONT_ANGLE"], child["COLOR"], child["COLORTYPE"]})
			case "_X_GROUP":
				result.Groups = append(result.Groups, SettingsGroup{e, child["REF_OI"], child["ACCESSTYPE"], child["DEFTHEME_OI"], child["DEFUINTERFACE_OI"]})
			case "_X_LSFONT":
				result.LocalFonts = append(result.LocalFonts, SettingsLocalFont{e, child["FONT_FACE"], child["POINT_SIZE_10X"], child["FONT_RESTRICTED"], child["CAN_NORM"], child["CAN_BOLD"], child["CAN_ITALIC"], child["CAN_STRIKE"], child["CAN_UNDERLINE"]})
			default:
				target := map[string]string{"_X_COLORFAM": "COLOR_FAMILY", "_X_FACE": "FONTFACE", "_X_LDTHM": "LIVE_THEME", "_X_LDUIN": "LIVE_UINTERFACE", "_X_OUTDEV": "OUTDEV", "_X_STYLESHT": "STYLE_SHEET"}[suffix]
				result.Resources = append(result.Resources, SettingsResource{e, target, child["REF_OI"]})
			}
		}
		stats.RowsReturned += len(children)
	}
	stats.RowsReturned++
	if err := tx.Rollback(); err != nil {
		return nil, stats, err
	}
	return result, stats, nil
}

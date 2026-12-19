package exstream

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (s Store) applicationIncludedBy(ctx context.Context, appOI int64, mode string) ([]ApplicationRef, error) {
	exists, err := s.tableExists(ctx, "APPL_X_APPL")
	if err != nil || !exists {
		return nil, err
	}
	return s.applicationOwnerRefs(ctx, "APPL_X_APPL", appOI, mode)
}

func (s Store) applicationSearchKeys(ctx context.Context, app ApplicationVersion) ([]ApplicationSearchKey, error) {
	exists, err := s.tableExists(ctx, "APPL_SEARCHKEY")
	if err != nil || !exists {
		return nil, err
	}
	rows, err := s.applicationReferenceRows(ctx, rowstore.ApplicationReferenceRead{Table: "APPL_SEARCHKEY", OI: app.OI, Version: app.Version})
	if err != nil {
		return nil, err
	}
	result := make([]ApplicationSearchKey, 0, len(rows))
	for _, row := range rows {
		item := ApplicationSearchKey{Seq: row.Integer("SEQ_NUM"), DXFElement: "search-key", Name: row.Text("KEYNAME"),
			KeyTypeCode: row.Text("KEYTYPE"), PlacementCode: row.Text("KEYPLACEMENT"), StaticValue: row.Text("STATICVALUE"),
			PDLCode: row.Text("KEYPDL"), MethodCode: row.Text("KEYMETHOD"), TimingCode: row.Text("KEYTIMING"),
			WhichPagesCode: row.Text("WHICHPAGES"), WhereIncludeCode: row.Text("WHERE_INCLUDE"),
			NotCreateEmpty: truthyDBValue(row.Text("NOTCREATEEMPTY")), IncludeBanners: truthyDBValue(row.Text("INCLUDEBANNERS"))}
		item.KeyType = searchKeyEnumLabel("KEYTYPE", item.KeyTypeCode)
		item.Placement = searchKeyEnumLabel("KEYPLACEMENT", item.PlacementCode)
		item.PDL = searchKeyEnumLabel("KEYPDL", item.PDLCode)
		item.Method = searchKeyEnumLabel("KEYMETHOD", item.MethodCode)
		item.Timing = searchKeyEnumLabel("KEYTIMING", item.TimingCode)
		item.WhichPages = searchKeyEnumLabel("WHICHPAGES", item.WhichPagesCode)
		item.WhereInclude = searchKeyEnumLabel("WHERE_INCLUDE", item.WhereIncludeCode)
		item.Variable, err = s.optionalObjectRef(ctx, "variable", "E_VARIABLE", "application_search_key_variable", parseInt(row.Text("VARIABLE_OI")))
		if err != nil {
			return result, err
		}
		item.Page, err = s.optionalObjectRef(ctx, "page", "MESSAGE", "application_search_key_page", parseInt(row.Text("PAGE_OI")))
		if err != nil {
			return result, err
		}
		item.LibrarySearchKey, err = s.optionalObjectRef(ctx, "search_key", "E_LIBSEARCHKEY", "application_search_key_library_key", parseInt(row.Text("LIBSEARCHKEY_OI")))
		if err != nil {
			return result, err
		}
		item.OutputQueue, err = s.optionalObjectRef(ctx, "output_queue", "OUTPUT_QUEUE", "application_search_key_output_queue", parseInt(row.Text("OUTPUTQUEUE_OI")))
		if err != nil {
			return result, err
		}
		result = append(result, item)
	}
	return result, nil
}

func (s Store) applicationBarcodePrefixes(ctx context.Context, app ApplicationVersion) ([]ApplicationBarcodePrefix, error) {
	exists, err := s.tableExists(ctx, "APPL_X_BCAPRE")
	if err != nil || !exists {
		return nil, err
	}
	rows, err := s.applicationReferenceRows(ctx, rowstore.ApplicationReferenceRead{Table: "APPL_X_BCAPRE", OI: app.OI, Version: app.Version})
	if err != nil {
		return nil, err
	}

	result := make([]ApplicationBarcodePrefix, 0, len(rows))
	for _, row := range rows {
		item := ApplicationBarcodePrefix{Seq: row.Integer("SEQ_NUM"), RefOI: row.Integer("REF_OI"), IsDefault: truthyDBValue(row.Text("ISDEFAULT"))}
		item.ContainerLabel, err = s.optionalObjectRef(ctx, "container_label", "CONTAINER_LABEL", "application_barcode_prefix", item.RefOI)
		if err != nil {
			return result, err
		}
		item.OutputDevice, err = s.optionalObjectRef(ctx, "output_device", "OUTDEV", "application_barcode_prefix_output_device", parseInt(row.Text("OUTPUT_OI")))
		if err != nil {
			return result, err
		}
		result = append(result, item)
	}
	return result, nil
}

func (s Store) optionalObjectRef(ctx context.Context, kind, table, role string, oi int64) (*ObjectRef, error) {
	if oi == 0 {
		return nil, nil
	}
	ref, err := s.lookupObjectRef(ctx, kind, table, role, oi)
	if err != nil {
		return nil, err
	}
	return &ref, nil
}

func objectRefPointerSlice(ref *ObjectRef) []ObjectRef {
	if ref == nil || ref.OI == 0 {
		return nil
	}
	return []ObjectRef{*ref}
}

func (s Store) barcodeBuildParts(ctx context.Context, barcode ObjectRef) ([]BarcodeBuildPart, error) {
	exists, err := s.tableExists(ctx, "E_BARCODE_SECTION")
	if err != nil || !exists {
		return nil, err
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("barcode sections require the shared read model")
	}
	sections, _, err := s.readModel.BarcodeSections(ctx, barcode.OI, barcode.Version)
	if err != nil {
		return nil, err
	}
	type rawPart struct {
		item  BarcodeBuildPart
		refOI sql.NullString
	}
	var raw []rawPart
	for _, section := range sections {
		fields := section.ReadFields()
		var value rawPart
		var seq sql.NullInt64
		if err := seq.Scan(fields["SEQ_NUM"]); err != nil {
			return nil, err
		}
		if !seq.Valid {
			return nil, fmt.Errorf("barcode section SEQ_NUM is NULL")
		}
		value.item.Seq = seq.Int64
		var digits, partType, textValue sql.NullString
		for _, field := range []struct {
			name   string
			target *sql.NullString
		}{
			{"REF_OI", &value.refOI}, {"DIGITS", &digits}, {"PARTTYPE", &partType}, {"TEXT_VALUE", &textValue},
		} {
			if err := field.target.Scan(fields[field.name]); err != nil {
				return nil, err
			}
		}
		value.item.DXFElement = "build-part"
		value.item.RefOI = parseInt(value.refOI.String)
		value.item.Digits = strings.TrimSpace(digits.String)
		value.item.PartTypeCode = strings.TrimSpace(partType.String)
		if value.item.PartTypeCode == "1" {
			value.item.PartType = "variable"
		}
		value.item.UseMap = truthyDBValue(fields["USEMAP"])
		value.item.AllowZero = truthyDBValue(fields["ALLOWZERO"])
		value.item.TextValue = textValue.String
		raw = append(raw, value)
	}
	// The adapter has drained and closed the section cursor before any labels.
	result := make([]BarcodeBuildPart, 0, len(raw))
	for _, value := range raw {
		if value.item.PartType == "variable" {
			value.item.Variable, err = s.optionalObjectRef(ctx, "variable", "E_VARIABLE", "barcode_build_part_variable", parseInt(value.refOI.String))
			if err != nil {
				return result, err
			}
		}
		result = append(result, value.item)
	}
	return result, nil
}

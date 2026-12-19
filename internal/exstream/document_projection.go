package exstream

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

func projectDocumentVersion(doc designmodel.DocumentScalars) DocumentVersion {
	version, status := doc.Integer("VERSION"), doc.Integer("VERSION_STATUS")
	item := DocumentVersion{OI: doc.Integer("OI"), Version: version, DisplayVersion: displayVersion(version), DXFElement: "document", DXFReference: "document",
		Name: doc.Text("NAME"), Description: doc.Text("DESCRIPTION"), Status: status, StatusLabel: VersionStatusLabel(status), VersionDescription: doc.Text("VERSION_DESCRIPT"),
		CheckoutUser: doc.Text("CHECKOUTUSER"), Created: doc.Text("EDIT_CREATED"), LastEdited: doc.Text("EDIT_LASTEDITED"), ApprovedBy: doc.Text("VERSION_APPROVEDBY"), Approved: doc.Text("VERSION_APPROVED"),
		RuleOI: strings.TrimSpace(doc.Text("RULE_OI")), BackPageOI: strings.TrimSpace(doc.Text("BACKPAGE_OI")), EditablePropertyOI: strings.TrimSpace(doc.Text("EDITABLE_PROP_OI")), Pages: doc.Integer("PAGES"), DocType: strings.TrimSpace(doc.Text("DOCTYPE"))}
	for column, target := range map[string]*string{"FOLDER_OI": &item.FolderOI, "CHECKOUTSTATUS": &item.CheckoutStatus} {
		if !doc.Stored(column).IsNull() {
			*target = strconv.FormatInt(doc.Integer(column), 10)
		}
	}
	for _, field := range []struct{ name, column string }{
		{"document_type", "DOCTYPE"}, {"restart_page_count", "RESTARTPAGECOUNT"}, {"back_page_type", "BACKPAGETYPE"}, {"back_page_oi", "BACKPAGE_OI"},
		{"editable_property_oi", "EDITABLE_PROP_OI"}, {"data_section_use", "DATASECTIONUSE"}, {"data_section_name", "DATASECTIONNAME"},
		{"restart_doc_count", "RESTARTDOCCOUNT"}, {"doc_number_type", "DOCNUMTYPE"}, {"page_number_type", "PAGENUMTYPE"}, {"separator_type", "SEPARATOR"},
		{"duplex_mode", "DUPLEXMODE"}, {"frame_fill_method", "FRAMEFILLTYPE"}, {"jurisdiction_use", "JURISDICTIONUSE"}, {"rule_run_time", "RULERUNTIME"},
		{"paper_type_variable_oi", "PTVAR_OI"}, {"duplex_control", "DUPLEXCONTROL"}, {"message_selection", "MSGINCMODE"}, {"message_selection_variable_oi", "MSGINCVAR_OI"},
		{"paragraph_selection", "PARAINCMODE"}, {"paragraph_selection_variable_oi", "PARAINCVAR_OI"}, {"doc_combine_1", "DOC_COMBINE1"}, {"doc_combine_2", "DOC_COMBINE2"},
		{"doc_prefix", "PREFIX"}, {"id_variable_oi", "ID_VAR_OI"}, {"section_name_node_location", "SEC_NAME_NODE_LOC"},
	} {
		value := doc.Text(field.column)
		if field.column == "DOCTYPE" {
			value = item.DocType
		}
		if strings.TrimSpace(value) == "" {
			continue
		}
		property := ObjectProperty{Name: field.name, Value: value}
		if label := documentEnumLabel(field.column, value); label != "" {
			property.Code = value
			property.Label = label
		}
		item.Properties = append(item.Properties, property)
	}
	return item
}

func (s Store) documentRows(ctx context.Context, fields []string, owners []objectVersion) ([]designmodel.DocumentScalars, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("document reads require the shared read model")
	}
	owners = uniqueObjectVersions(owners)
	sortObjectVersions(owners)
	var result []designmodel.DocumentScalars
	for start := 0; start < len(owners); start += s.batchSize() {
		var pairs []designmodel.ObjectVersion
		for _, owner := range owners[start:min(start+s.batchSize(), len(owners))] {
			if owner.OI == 0 || owner.Version == 0 || owner.OI < math.MinInt32 || owner.OI > math.MaxInt32 || owner.Version < math.MinInt32 || owner.Version > math.MaxInt32 {
				continue
			}
			pairs = append(pairs, designmodel.ObjectVersion{OI: int32(owner.OI), Version: int32(owner.Version)})
		}
		docs, _, err := s.readModel.DocumentRows(ctx, fields, pairs)
		if err != nil {
			return nil, err
		}
		result = append(result, docs...)
	}
	return result, nil
}

func (s Store) contentTreeDocumentColumnRefs(ctx context.Context, owners []objectVersion, refs []contentTreeColumnRef) ([]ObjectRef, error) {
	fields := make([]string, len(refs))
	for i, ref := range refs {
		fields[i] = ref.Column
	}
	docs, err := s.documentRows(ctx, fields, owners)
	if err != nil {
		return nil, err
	}
	var result []ObjectRef
	for _, doc := range docs {
		for _, field := range refs {
			if oi := doc.Integer(field.Column); oi != 0 {
				ref, err := s.lookupObjectRef(ctx, field.Kind, field.TargetTable, field.Role, oi)
				if err != nil {
					return result, err
				}
				result = append(result, ref)
			}
		}
	}
	return result, nil
}

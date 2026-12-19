package exstream

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (s Store) namedObjectDescription(ctx context.Context, kind, table, name, mode string) (ObjectDescription, error) {
	row, err := s.selectNamedRow(ctx, table, name, mode)
	if err != nil {
		return ObjectDescription{}, err
	}
	object := ObjectRef{
		Role:           kind,
		DXFElement:     objectRefDXFElement(kind),
		DXFReference:   objectRefDXFReference(kind),
		OI:             parseInt(row["OI"]),
		Version:        parseInt(row["VERSION"]),
		DisplayVersion: displayVersion(parseInt(row["VERSION"])),
		Name:           row["NAME"],
		Status:         parseInt(row["VERSION_STATUS"]),
		StatusLabel:    VersionStatusLabel(parseInt(row["VERSION_STATUS"])),
	}
	result := ObjectDescription{
		Kind:    kind,
		Table:   table,
		Mode:    mode,
		Object:  object,
		Columns: row,
	}
	return result, nil
}

func (s Store) libraryObjectDetails(ctx context.Context, description ObjectDescription) (LibraryObject, error) {
	row := description.Columns
	details := LibraryObject{
		Summary:     description.Object,
		Description: row["DESCRIPTION"],
		FolderOI:    row["FOLDER_OI"],
		Lifecycle: VariableLifecycle{
			Status:             description.Object.Status,
			StatusLabel:        description.Object.StatusLabel,
			VersionDescription: row["VERSION_DESCRIPT"],
			Created:            row["EDIT_CREATED"],
			CreatedBy:          row["EDIT_CREATEDBY"],
			EditCount:          row["EDIT_EDITCOUNT"],
			EditedBy:           row["EDIT_EDITEDBY"],
			LastEdited:         row["EDIT_LASTEDITED"],
			SubmittedBy:        row["VERS_SUBMITTEDBY"],
			Submitted:          row["VERS_SUBMITTED"],
			ApprovedBy:         row["VERSION_APPROVEDBY"],
			Approved:           row["VERSION_APPROVED"],
			CheckoutStatus:     row["CHECKOUTSTATUS"],
			CheckoutUser:       row["CHECKOUTUSER"],
			CheckoutDate:       row["CHECKOUTDATE"],
			QuickfixStatus:     row["QUICKFIX_STATUS"],
			QuickfixVersion:    row["QUICKFIX_VERSION"],
		},
		TypeCode:     firstNonEmpty(row["COMPTYPE"], row["EFUNCTIONTYPE"], row["EDATATYPE"], row["EFRAMETYPE"]),
		RuleText:     descriptionLibraryRuleScalars(row).DescriptionSource(),
		CodeText:     firstNonEmpty(row["CODE_TEXT"], row["CODETEXT"]),
		HasContent:   strings.TrimSpace(row["CONTENT"]) != "",
		ContentBytes: int64(len(row["CONTENT"])),
	}
	if details.HasContent {
		decoded := decodeRowContentPayload(description.Table, row)
		details.DecodedPayload = &decoded
	}
	if folderOI := parseInt(details.FolderOI); folderOI != 0 {
		folders, err := s.folders(ctx)
		if err != nil {
			return details, err
		}
		details.FolderPath = resolveFolderPath(folders, folderOI)
		details.Folder = folderObjectRef(folders, folderOI)
	}
	if styleSheetOI := parseInt(row["STYLESHEET_OI"]); styleSheetOI != 0 {
		ref, err := s.lookupObjectRef(ctx, "style_sheet", "STYLE_SHEET", "style_sheet", styleSheetOI)
		if err != nil {
			return details, err
		}
		details.References = append(details.References, ref)
	}
	if ruleOI := parseInt(row["RULE_OI"]); ruleOI != 0 {
		ref, ruleText, err := s.lookupLibraryRule(ctx, ruleOI)
		if err != nil {
			return details, err
		}
		ruleRef := ruleFindingRef(ref)
		ruleRef.Role = "usage_rule"
		details.References = append(details.References, ruleRef)
		appendRuleProperty := func(name, code, label string) {
			if strings.TrimSpace(code) != "" || strings.TrimSpace(label) != "" {
				details.Properties = append(details.Properties, ObjectProperty{
					Name:  "usage_rule_" + name,
					Value: code,
					Code:  code,
					Label: label,
				})
			}
		}
		appendRuleProperty("advanced", ref.AdvancedCode, ref.Advanced)
		appendRuleProperty("default_include", ref.DefaultIncludeCode, ref.DefaultInclude)
		appendRuleProperty("in_library", ref.InLibraryCode, ref.InLibrary)
		if strings.TrimSpace(ref.MaxCopies) != "" {
			details.Properties = append(details.Properties, ObjectProperty{Name: "usage_rule_max_copies", Value: ref.MaxCopies})
		}
		appendRuleProperty("trace_level", ref.TraceLevelCode, ref.TraceLevel)
		appendRuleProperty("watch_level", ref.WatchLevelCode, ref.WatchLevel)
		if strings.TrimSpace(details.RuleText) == "" {
			details.RuleText = ruleText
		}
	}

	if description.Kind != "library_component" {
		return details, nil
	}
	relationRefs, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
		storageResourceRelation([]objectVersion{{OI: description.Object.OI, Version: description.Object.Version}}, "library_component_barcode", "barcode", "library_component_barcode_reference"),
		storageResourceRelation([]objectVersion{{OI: description.Object.OI, Version: description.Object.Version}}, "library_component_search_key", "search_key", "library_component_search_key_reference"),
		storageResourceRelation([]objectVersion{{OI: description.Object.OI, Version: description.Object.Version}}, "library_component_style", "style", "library_component_style_reference"),
		storageResourceRelation([]objectVersion{{OI: description.Object.OI, Version: description.Object.Version}}, "library_component_named_color", "named_color", "library_component_named_color_reference"),
		storageResourceRelation([]objectVersion{{OI: description.Object.OI, Version: description.Object.Version}}, "library_component_color_family", "color_family", "library_component_color_family_reference"),
		storageResourceRelation([]objectVersion{{OI: description.Object.OI, Version: description.Object.Version}}, "library_component_font", "font", "library_component_font_reference"),
		storageResourceRelation([]objectVersion{{OI: description.Object.OI, Version: description.Object.Version}}, "library_component_variable", "variable", "library_component_variable_reference"),
		storageResourceRelation([]objectVersion{{OI: description.Object.OI, Version: description.Object.Version}}, "library_component_function", "function", "library_component_function_reference"),
		storageResourceRelation([]objectVersion{{OI: description.Object.OI, Version: description.Object.Version}}, "library_component_field", "field", "library_component_field_reference"),
		storageResourceRelation([]objectVersion{{OI: description.Object.OI, Version: description.Object.Version}}, "library_component_rule", "rule", "library_component_rule_reference"),
		storageResourceRelation([]objectVersion{{OI: description.Object.OI, Version: description.Object.Version}}, "library_component_hyperlink", "hyperlink_anchor", "library_component_hyperlink_anchor_reference"),
		storageResourceRelation([]objectVersion{{OI: description.Object.OI, Version: description.Object.Version}}, "library_component_internal_role", "internal_role", "library_component_internal_role_reference"),
	})
	if err != nil {
		return details, err
	}
	details.References = append(details.References, relationRefs...)
	return details, nil
}

func (s Store) SupportObjectDescription(ctx context.Context, name, mode string, options SupportObjectOptions) (ObjectDescription, error) {
	s = s.WithMode(mode)
	row, err := s.selectNamedSupportRow(ctx, options.Table, name, mode)
	if err != nil {
		return ObjectDescription{}, err
	}
	return s.supportObjectDescriptionFromRow(ctx, row, mode, options)
}

func (s Store) supportObjectDescriptionFromRow(ctx context.Context, row map[string]string, mode string, options SupportObjectOptions) (ObjectDescription, error) {
	object := ObjectRef{
		Role:           options.Kind,
		DXFElement:     objectRefDXFElement(options.Kind),
		DXFReference:   objectRefDXFReference(options.Kind),
		OI:             parseInt(row["OI"]),
		Version:        parseInt(row["VERSION"]),
		DisplayVersion: displayVersion(parseInt(row["VERSION"])),
		Name:           row["NAME"],
	}
	if _, ok := row["VERSION_STATUS"]; ok {
		object.Status = parseInt(row["VERSION_STATUS"])
		object.StatusLabel = VersionStatusLabel(object.Status)
	} else if status, label, settled := settledRowStatus(options.Table, row); settled {
		// A table with no lifecycle column still says which rows are in the
		// Trashcan: a row whose FOLDER_OI is the Trashcan folder. The one lifecycle
		// rule reads that link, and the row publishes the deleted label with no
		// numeric code, the shape every row without a stored code has.
		object.Status, object.StatusLabel = status, label
	}
	result := ObjectDescription{
		Kind:    options.Kind,
		Table:   options.Table,
		Mode:    mode,
		Object:  object,
		Columns: row,
	}
	details, err := s.supportObjectDetails(ctx, result, options)
	if err != nil {
		return result, err
	}
	result.Details = &details
	return result, nil
}

// Each handler owns its family's typed read and presentation conversion.
var supportHeaderHandlers = map[string]func(Store, context.Context, string, string) (map[string]string, error){
	"DESIGN_LAYER": supportDescriptionHandler("DESIGN_LAYER", "design layer", (*designmodel.Model).DesignLayerDescription, false),
	"OUTDEV":       Store.outputDeviceDescriptionColumns,
	"STYLES": func(s Store, ctx context.Context, name, mode string) (map[string]string, error) {
		return s.styleDescriptionColumns(ctx, "STYLES", name, mode)
	},
	"STYLE_SHEET": func(s Store, ctx context.Context, name, mode string) (map[string]string, error) {
		return s.styleDescriptionColumns(ctx, "STYLE_SHEET", name, mode)
	},
	"BIN_CONTENTS":    Store.binContentDescriptionColumns,
	"INSERT_DEVICE":   Store.inserterDescriptionColumns,
	"E_BARCODE":       Store.barcodeDescriptionColumns,
	"METADATA":        Store.metadataDescriptionColumns,
	"NAMED_COLOR":     supportDescriptionHandler("NAMED_COLOR", "named color", (*designmodel.Model).NamedColorDescription, false),
	"CASCADING_STYLE": Store.cascadingStyleDescriptionColumns,
	"BANNER_PAGE":     Store.bannerPageDescriptionColumns,
	"E_LIBSEARCHKEY":  Store.searchKeyDescriptionColumns,
	"FONTFACE":        Store.fontFaceDescriptionColumns,
	"OUTPUT_QUEUE":    Store.outputQueueDescriptionColumns,
	"E_PAPERTYPE": func(s Store, ctx context.Context, name, mode string) (map[string]string, error) {
		return s.paperLanguageDescriptionColumns(ctx, "E_PAPERTYPE", name, mode)
	},
	"E_LANGUAGE": func(s Store, ctx context.Context, name, mode string) (map[string]string, error) {
		return s.paperLanguageDescriptionColumns(ctx, "E_LANGUAGE", name, mode)
	},
	"FORM_FIELD":        supportDescriptionHandler("FORM_FIELD", "FORM_FIELD", (*designmodel.Model).FormFieldDescription, true),
	"EDITABLE_PROPERTY": supportDescriptionHandler("EDITABLE_PROPERTY", "EDITABLE_PROPERTY", (*designmodel.Model).EditablePropertyDescription, true),
	"HYPERLINK_ANCHOR":  supportDescriptionHandler("HYPERLINK_ANCHOR", "HYPERLINK_ANCHOR", (*designmodel.Model).HyperlinkAnchorDescription, true),
	"E_VARIABLE":        supportDescriptionHandler("E_VARIABLE", "E_VARIABLE", (*designmodel.Model).ContentVariableDescription, true),
	"MESSAGE":           Store.messageDescriptionColumns,
	"USER_ENCODING":     supportDescriptionHandler("USER_ENCODING", "USER_ENCODING", (*designmodel.Model).UserEncodingDescription, false),
	"REGIONAL_SETTINGS": supportDescriptionHandler("REGIONAL_SETTINGS", "REGIONAL_SETTINGS", (*designmodel.Model).RegionalSettingsDescription, false),
	// The two settings kinds list by the name the mode publishes, while their own
	// describe command reads one exact version's body, so the selector these two
	// give is the listing's, not the body's.
	"LIVE_THEME":       supportDescriptionHandler("LIVE_THEME", "LIVE_THEME", (*designmodel.Model).LiveThemeDescription, false),
	"EMPOWER_SETTINGS": supportDescriptionHandler("EMPOWER_SETTINGS", "EMPOWER_SETTINGS", (*designmodel.Model).EmpowerSettingsDescription, false),
	"CAMPAIGN":         supportDescriptionHandler("CAMPAIGN", "CAMPAIGN", (*designmodel.Model).CampaignDescription, false),
	"PAGETEMPLATE":     supportDescriptionHandler("PAGETEMPLATE", "PAGETEMPLATE", (*designmodel.Model).PageTemplateDescription, false),
	"E_TEMPLATE":       supportDescriptionHandler("E_TEMPLATE", "E_TEMPLATE", (*designmodel.Model).TemplateDescription, false),
	"MESSAGETYPE":      namedHeaderHandler("message_type", (*designmodel.Model).MessageTypeByOI, (*designmodel.Model).MessageTypeByName),
	"COLOR_FAMILY":     namedHeaderHandler("color_family", (*designmodel.Model).ColorFamilyByOI, (*designmodel.Model).ColorFamilyByName),
	"CONTAINER_LABEL":  namedHeaderHandler("container_label", (*designmodel.Model).ContainerLabelByOI, (*designmodel.Model).ContainerLabelByName),
	"NAMED_FLOW": func(s Store, ctx context.Context, name, mode string) (map[string]string, error) {
		if s.readModel == nil {
			return nil, fmt.Errorf("named flow reads require the shared read model")
		}
		var header *designmodel.NamedFlowHeader
		var err error
		if oi := parseInt(name); oi != 0 {
			header, _, err = s.readModel.NamedFlowByOI(ctx, oi, designmodel.VersionMode(mode))
		} else {
			header, _, err = s.readModel.NamedFlowByName(ctx, name, designmodel.VersionMode(mode))
		}
		if err != nil {
			return nil, err
		}
		if header == nil {
			return nil, notFoundf("named_flow %q not found for mode %q", name, mode)
		}
		return supportHeaderColumns(header), nil
	},
	// FONT names its rows by face rather than by NAME, and a rendered font label
	// is composed from four columns, so it resolves the label the font describe
	// command resolves instead of matching a column here.
	"FONT": func(s Store, ctx context.Context, name, _ string) (map[string]string, error) {
		if s.readModel == nil {
			return nil, fmt.Errorf("font reads require the shared read model")
		}
		header, _, err := s.selectFontHeader(ctx, s.readModel, name)
		if err != nil {
			return nil, err
		}
		return supportHeaderColumns(header), nil
	},
	// An application is read through its typed property projection, which already
	// selects the version the mode publishes.
	"APPLICATION": func(s Store, ctx context.Context, name, mode string) (map[string]string, error) {
		app, err := s.selectApplicationProperties(ctx, name, mode)
		if err != nil {
			return nil, err
		}
		return map[string]string{
			"OI": strconv.FormatInt(app.OI, 10), "VERSION": strconv.FormatInt(app.Version, 10), "NAME": app.Name,
		}, nil
	},
}

// namedHeaderHandler builds the name selector for a kind whose model offers one
// header read per key and no mode argument, so a request names the same object
// the kind's describe command names.
func namedHeaderHandler[H comparable](
	readKind string,
	byOI func(*designmodel.Model, context.Context, int64) (H, designmodel.LoadStats, error),
	byName func(*designmodel.Model, context.Context, string) (H, designmodel.LoadStats, error),
) func(Store, context.Context, string, string) (map[string]string, error) {
	return func(s Store, ctx context.Context, name, _ string) (map[string]string, error) {
		if s.readModel == nil {
			return nil, fmt.Errorf("%s reads require the shared read model", readKind)
		}
		var header H
		var err error
		label := name
		if oi := parseInt(name); oi != 0 {
			label = "OI " + name
			header, _, err = byOI(s.readModel, ctx, oi)
		} else {
			header, _, err = byName(s.readModel, ctx, name)
		}
		if err != nil {
			return nil, err
		}
		var absent H
		if header == absent {
			return nil, notFoundf("%s %q not found", readKind, label)
		}
		return supportHeaderColumns(header), nil
	}
}

// supportHeaderColumns renders one model header as the stored column map the
// shared readers take. Model headers disagree about the field shape they expose
// - a scanned row of Value or a row of driver values - so the two shapes are both
// accepted here instead of at every caller.
func supportHeaderColumns[H any](header H) map[string]string {
	columns := map[string]string{}
	keep := func(column, text string) {
		if strings.TrimSpace(text) != "" {
			columns[column] = text
		}
	}
	switch header := any(header).(type) {
	case interface{ ReadFields() rowstore.Row }:
		for column, value := range header.ReadFields() {
			keep(column, value.ReadText())
		}
	case interface{ ReadFields() rowstore.PhysicalRow }:
		for column, value := range header.ReadFields() {
			keep(column, valueString(value))
		}
	}
	return columns
}

func (s Store) selectNamedSupportRow(ctx context.Context, table, name, mode string) (map[string]string, error) {
	if handler := supportHeaderHandlers[table]; handler != nil {
		return handler(s, ctx, name, mode)
	}
	return nil, fmt.Errorf("unsupported support description table %q", table)
}

// The model loaders expose distinct family headers; presentation stays here.
func supportDescriptionHandler[H interface {
	comparable
	ReadFields() rowstore.PhysicalRow
}](table, readKind string, load func(*designmodel.Model, context.Context, string, designmodel.VersionMode) (H, designmodel.LoadStats, error), normalize bool) func(Store, context.Context, string, string) (map[string]string, error) {
	return func(s Store, ctx context.Context, name, mode string) (map[string]string, error) {
		if s.readModel == nil {
			return nil, fmt.Errorf("%s reads require the shared read model", readKind)
		}
		header, _, err := load(s.readModel, ctx, name, designmodel.VersionMode(mode))
		if err != nil {
			return nil, err
		}
		var absent H
		if header == absent {
			label := name
			if parseInt(name) != 0 {
				label = "OI " + name
			}
			return nil, notFoundf("%s %q not found for mode %q", objectKindForTable(table), label, mode)
		}
		columns := map[string]string{}
		fields := header.ReadFields()
		var order []string
		if ordered, ok := any(header).(interface{ Columns() []string }); ok {
			order = ordered.Columns()
		} else {
			order = make([]string, 0, len(fields))
			for field := range fields {
				order = append(order, field)
			}
		}
		for _, field := range order {
			raw := fields[field]
			value := valueString(raw)
			if normalize {
				value, err = repositoryRowValue(table, field, raw)
				if err != nil {
					return nil, err
				}
			}
			if strings.TrimSpace(value) != "" {
				columns[field] = value
			}
		}
		return columns, nil
	}
}

func (s Store) supportObjectDetails(ctx context.Context, description ObjectDescription, options SupportObjectOptions) (LibraryObject, error) {
	// The families that make this object used are declared once, by kind, so
	// describe publishes exactly the direct users `object where-used` walks. See
	// supportUsageByKind.
	if usage, held := supportUsageByKind[options.Kind]; held {
		options.UsedBy, options.ComponentUsedBy, options.LayoutFrameUsedBy = usage.UsedBy, usage.ComponentUsedBy, usage.LayoutFrameUsedBy
	}
	details, err := s.libraryObjectDetails(ctx, description)
	if err != nil {
		return details, err
	}
	var typeParts []string
	for _, column := range options.TypeColumns {
		if value := strings.TrimSpace(description.Columns[column]); value != "" {
			typeParts = append(typeParts, supportObjectPropertyName(options.Kind, column)+"="+supportObjectPropertyValue(options.Kind, column, value))
		}
	}
	if len(typeParts) > 0 {
		details.TypeCode = strings.Join(typeParts, "; ")
	}
	details.DXFElement = supportObjectDXFElement(options.Kind)
	for _, column := range options.PropertyColumns {
		value := strings.TrimSpace(description.Columns[column])
		if value == "" {
			continue
		}
		property := ObjectProperty{
			Name:  supportObjectPropertyName(options.Kind, column),
			Value: value,
		}
		if label := supportObjectEnumLabel(options.Kind, column, value); label != "" {
			property.Code = value
			property.Label = label
		}
		details.Properties = append(details.Properties, property)
	}
	if options.ContentColumn != "" {
		content := description.Columns[options.ContentColumn]
		details.HasContent = strings.TrimSpace(content) != ""
		details.ContentBytes = int64(len(content))
	}
	if options.ComponentOwnerTN != "" {
		components, err := s.componentRefsForOwnerVersion(ctx, description.Object.OI, description.Object.Version, options.ComponentOwnerTN)
		if err != nil {
			return details, err
		}
		details.Components, err = s.contentComponents(ctx, components, 0, 0, 0, map[string]bool{})
		if err != nil {
			return details, err
		}
	}
	// componentReads collects the component-use families this answer reads so the
	// used-by list below can name their owners beside the column and relation uses.
	var componentReads []describeComponentUseRead
	// RefColumns is a map, so it has no declaration order. Emit these
	// references by source-column name instead of Go's random map order.
	columns := make([]string, 0, len(options.RefColumns))
	for column := range options.RefColumns {
		columns = append(columns, column)
	}
	sort.Strings(columns)
	for _, column := range columns {
		refInfo := options.RefColumns[column]
		oi := parseInt(description.Columns[column])
		if oi == 0 {
			continue
		}
		ref, err := s.lookupObjectRef(ctx, refInfo.Kind, refInfo.Table, refInfo.Role, oi)
		if err != nil {
			return details, err
		}
		details.References = append(details.References, ref)
	}
	for _, column := range options.ComponentUsedBy {
		uses, usesTruncated, allUses, err := describeComponentUseFamily(func(bound int) ([]ComponentUse, bool, error) {
			return s.componentUsesByRef(ctx, column, description.Object.OI, description.Mode, bound)
		})
		if err != nil {
			return details, err
		}
		details.addComponentUses(uses, usesTruncated)
		componentReads = append(componentReads, describeComponentUseRead{uses: allUses, role: WhereUsedComponent})
	}
	details.UsedByObjects, details.UsedByObjectsTruncated, err = s.describeUsedBy(ctx, description.Object.OI, options.Table, options.UsedBy, componentReads)
	if err != nil {
		return details, err
	}
	for _, frameUse := range options.LayoutFrameUsedBy {
		uses, truncated, err := s.layoutFrameUsesByRef(ctx, frameUse.Column, frameUse.Role, description.Object.OI, description.Mode, componentUseBound)
		if err != nil {
			return details, err
		}
		details.addLayoutFrameUses(uses, truncated)
	}
	return details, nil
}

func supportObjectDXFElement(kind string) string {
	switch kind {
	case "barcode":
		return "barcode"
	case "banner_page":
		return "banner-page"
	case "bin_content":
		return "bin-content"
	case "campaign":
		return "campaign"
	case "color_family":
		return "color-family"
	case "container_label":
		return "container-label"
	case "cascading_stylesheet":
		return "cascading-style-sheet"
	// The container-label describe names its style sheet references with the
	// design word, so that route keeps its own spelling.
	case "cascading_style_sheet":
		return "cascading-style-sheet"
	case "data_file":
		return "data-file"
	case "design_layer":
		return "design-layer"
	case "folder":
		return "folder"
	case "font_face":
		return "font-face"
	case "font":
		return "font"
	case "inserter":
		return "inserter"
	case "metadata":
		return "metadata"
	case "message_template":
		return "message-template"
	case "named_flow":
		return "named-flow-frame"
	case "named_color":
		return "named-color"
	case "output_device":
		return "output-device"
	case "output_queue":
		return "output-queue"
	case "paper_type":
		return "paper-type"
	case "search_key":
		return "search-key"
	case "style_sheet", "stylesheet":
		return "stylesheet"
	default:
		return ""
	}
}

// supportObjectUsedBy names every object that refers to the one being described.
// A MESSAGE owner is named by the class its own row stores, through the same
// classifier `object where-used` uses (supportUseOwnerKind behind the shared owner
// resolver), so the paragraph that owns an inline rule is a paragraph here too and
// its dxf_element follows that class. The role word is the route:
// `page_rule` says the rule sits in MESSAGE.RULE_OI, and the class says what the
// row holding that column is. A MESSAGE row that states no class is published as a
// message.
//
// The read keeps every object whose published version stores the reference, so a
// widely used object publishes the objects that use it instead of whatever the
// first rows of the table named. The published list stops at the ceiling
// `object where-used` publishes at and says so through used_by_objects_truncated,
// the way the component and page-frame lists of the same details report their own
// bounds. A list that reaches the ceiling takes its entries from each kind of using
// object in turn, so it still names an object of every kind that stores the
// reference.
func (s Store) supportObjectUsedBy(ctx context.Context, oi int64, uses []SupportObjectUse) ([]ObjectRef, bool, error) {
	owners, err := s.supportObjectOwnerUses(ctx, oi, uses)
	if err != nil {
		return nil, false, err
	}
	return s.publishUsedBy(ctx, owners)
}

// describeUsedBy answers the same question for an object components use as well: it
// publishes the owners of the relation and column families in `uses` beside the
// owners of every component use in `componentReads`, as one list. Both come from the
// readers `object where-used` runs, so the two commands name the same owners, and the
// list keeps the ceiling, the per-family spread and the truncated flag `publishUsedBy`
// describes.
//
// A component use is kept once per owner table and number within a role, because one
// page can name the same rule through its own RULE_OI and through a rule list, and
// `object where-used` counts that page one user. `selfTable` names the table of the
// object being described: the walk excludes the queried object from its own users, so
// a library component whose content places itself names nobody, and it is dropped
// before the ceiling rather than after, where it would take a slot a real user
// should have. A relation that can name its own owner asks for the same exclusion on
// its own family through SupportObjectUse.ExcludeSelf.
func (s Store) describeUsedBy(ctx context.Context, oi int64, selfTable string, uses []SupportObjectUse, componentReads []describeComponentUseRead) ([]ObjectRef, bool, error) {
	owners, err := s.supportObjectOwnerUses(ctx, oi, uses)
	if err != nil {
		return nil, false, err
	}
	seen := make(map[string]bool, len(owners))
	for index, read := range componentReads {
		candidates, err := s.componentUseOwnerUses(ctx, read.uses, read.role)
		if err != nil {
			return nil, false, err
		}
		// One read is one family of the bounded list, so its owners keep their place
		// after the column and relation families instead of crowding them out.
		useIndex := len(uses) + index
		for _, one := range candidates {
			if selfTable != "" && one.use.Table == selfTable && one.ownerOI == oi {
				continue
			}
			key := one.use.Role + ":" + one.use.Table + ":" + strconv.FormatInt(one.ownerOI, 10)
			if seen[key] {
				continue
			}
			seen[key] = true
			one.useIndex = useIndex
			owners = append(owners, one)
		}
	}
	return s.publishUsedBy(ctx, owners)
}

// publishUsedBy sizes one used-by answer and names the owners it keeps. It applies
// the ceiling `object where-used` publishes at and reports the cut through the
// truncated flag that travels with the list, and a list that reaches the ceiling
// takes its entries from each use family in turn so it still names an object of
// every family that stores the reference. Only the entries that survive the ceiling
// are named, so a family with tens of thousands of candidate owners costs one
// bounded header read.
func (s Store) publishUsedBy(ctx context.Context, owners []supportObjectOwnerUse) ([]ObjectRef, bool, error) {
	kept, truncated := usedByWithinCeiling(owners, maxWhereUsedEntries)
	resolved, _, err := s.resolveSupportObjectOwners(ctx, kept)
	if err != nil {
		return nil, truncated, err
	}
	result := make([]ObjectRef, 0, len(resolved))
	for _, owner := range resolved {
		result = append(result, owner.ref)
	}
	return result, truncated, nil
}

// supportObjectReferences returns every row a support object references, in
// stored sequence. The read is already bounded to one owner, and that list is
// the answer itself, so it carries no row bound: a bound here would hide rows
// the caller could not tell were missing, and zero Limit reads every row on
// every backend.
func (s Store) supportObjectReferences(ctx context.Context, table string, ownerOI, ownerVersion int64, kind, targetTable, role string) ([]ObjectRef, error) {
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return nil, err
	}
	hasVersion, err := s.tableHasColumn(ctx, table, "OWNER_VERSION")
	if err != nil {
		return nil, err
	}
	rows, err := s.readRelationRows(ctx, designmodel.RelationRead{Table: table, Owners: []designmodel.RelationOwner{{OI: ownerOI, Version: ownerVersion}}, WithVersion: hasVersion && ownerVersion != 0, Fields: []string{"SEQ_NUM", "REF_OI"}, NonNullReference: true})
	if err != nil {
		return nil, err
	}
	related, err := relationRefRows(rows)
	if err != nil {
		return nil, err
	}
	if err := s.prefetchObjectRefs(ctx, kind, targetTable, relationRefOIs(related)); err != nil {
		return nil, err
	}

	var refs []ObjectRef
	seen := map[int64]bool{}
	for _, related := range related {
		if seen[related.RefOI] {
			continue
		}
		seen[related.RefOI] = true
		ref, err := s.lookupObjectRef(ctx, kind, targetTable, role, related.RefOI)
		if err != nil {
			return refs, err
		}
		if ref.OI == 0 {
			ref = ObjectRef{Role: role, DXFElement: objectRefDXFElement(kind), DXFReference: objectRefDXFReference(kind), OI: related.RefOI}
		} else {
			ref.Role = role
		}
		refs = append(refs, ref)
	}
	return refs, nil
}

// refObjectOwnerOIs is refObjectOIs without its 50-row cap. It reads
// distinct owner OIs, so a caller that filters them by selected owner version
// next sees every owner rather than the first page of physical rows.
func (s Store) refObjectOwnerOIs(ctx context.Context, table, refColumn string, refOI int64) ([]int64, error) {
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return nil, err
	}
	hasColumn, err := s.tableHasColumn(ctx, table, refColumn)
	if err != nil || !hasColumn {
		return nil, err
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("reverse references require the shared read model")
	}
	ids, _, err := s.readModel.ReferencingObjectOIs(ctx, table, refColumn, refOI)
	return ids, err
}

func (s Store) refObjectOIs(ctx context.Context, table, refColumn string, refOI int64) ([]int64, error) {
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return nil, err
	}
	hasColumn, err := s.tableHasColumn(ctx, table, refColumn)
	if err != nil || !hasColumn {
		return nil, err
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("reverse references require the shared read model")
	}
	ids, _, err := s.readModel.ReferencingObjects(ctx, table, refColumn, refOI)
	return ids, err
}

package exstream

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// ModelReadMaxIdentity is the largest identity an exact-version read accepts.
// Every physical OI and VERSION column is a signed 32-bit integer, so a larger
// caller input cannot name a stored row.
const ModelReadMaxIdentity = math.MaxInt32

// ValidateExactIdentity narrows one caller-supplied (OI, VERSION) to the stored
// identity range. It refuses anything outside it instead of casting, because a
// cast wraps: OI 4294967397 would otherwise read OI 1 and report a different
// object than the caller asked for.
func ValidateExactIdentity(oi, version int64) (int32, int32, error) {
	for _, item := range []struct {
		name  string
		value int64
	}{{name: "OI", value: oi}, {name: "VERSION", value: version}} {
		if item.value <= 0 || item.value > int64(ModelReadMaxIdentity) {
			return 0, 0, fmt.Errorf("%s %d is outside the stored identity range 1..%d", item.name, item.value, int64(ModelReadMaxIdentity))
		}
	}
	return int32(oi), int32(version), nil
}

// ModelReadModeExact is the mode an exact-identity description reports. The
// caller supplied both OI and VERSION, so no latest/approved selection ran and
// there is no resolved mode to report.
const ModelReadModeExact = "exact"

// OwnedRowSet is one owned child array an exact-identity description reports:
// the physical table and its stored rows in SEQ_NUM order. Rows keep every
// stored column. Nothing is renamed, labelled, deduplicated or defaulted, and
// nothing here is a stored image.
type OwnedRowSet struct {
	Table string              `json:"table"`
	Rows  []map[string]string `json:"rows"`
}

// UnsupportedOwnedRowSet names an owned child array a family's evidence records
// but this build does not load, with the reason. It travels beside the owned
// arrays because an omitted array would read as "this owner stores none", and a
// reason is what tells a caller the difference.
type UnsupportedOwnedRowSet struct {
	Table  string `json:"table"`
	Reason string `json:"reason"`
}

// modelReadHeaderColumns is the shared versioned-object header. A description
// reports these through object and details.lifecycle, so they are not repeated
// as properties. CONTENT is reported as a byte count instead of as text.
var modelReadHeaderColumns = map[string]bool{
	"OI": true, "VERSION": true, "NAME": true, "DESCRIPTION": true,
	"VERSION_STATUS": true, "VERSION_DESCRIPT": true,
	"EDIT_CREATED": true, "EDIT_CREATEDBY": true, "EDIT_EDITCOUNT": true,
	"EDIT_EDITEDBY": true, "EDIT_LASTEDITED": true,
	"VERS_SUBMITTEDBY": true, "VERS_SUBMITTED": true,
	"VERSION_APPROVEDBY": true, "VERSION_APPROVED": true,
	"CHECKOUTSTATUS": true, "CHECKOUTUSER": true, "CHECKOUTDATE": true,
	"QUICKFIX_STATUS": true, "QUICKFIX_VERSION": true,
	"CONTENT": true,
}

// ModelReadDescription describes one family at an exact (OI, VERSION).
//
// The identity is a caller input, never a selection: no latest/approved rule
// runs, so this read cannot answer a different version than the one asked for.
// A family whose typed read accepts a name and a mode is described through its
// own command instead, because that read does perform version selection.
func (s Store) ModelReadDescription(ctx context.Context, kind string, oi, version int64) (ObjectDescription, error) {
	family, ok := ModelReadFamilyFor(kind)
	if !ok {
		return ObjectDescription{}, fmt.Errorf("unknown model-read family %q", kind)
	}
	if family.Identity != ModelReadIdentityExact {
		return ObjectDescription{}, fmt.Errorf("%s is read by name and mode through %s", family.Table, family.Describe)
	}
	oi32, version32, err := ValidateExactIdentity(oi, version)
	if err != nil {
		return ObjectDescription{}, fmt.Errorf("%s: %w", strings.ToLower(family.Table), err)
	}
	if s.readModel == nil {
		return ObjectDescription{}, fmt.Errorf("%s reads require the shared read model", strings.ToLower(family.Table))
	}
	image, owned, unsupported, err := readExactModelImage(ctx, s.readModel, family.Table, oi32, version32)
	if err != nil || image == nil {
		// A family read reports its own errors, and some report an absent
		// row as an error rather than as nil. Probe the identity so an
		// absent (OI, VERSION) is an absence the caller can act on, not an
		// operational failure or a malformed image.
		exists, probeErr := s.readModel.ExactVersionExists(ctx, family.Table, oi32, version32)
		switch {
		case probeErr == nil && !exists:
			return ObjectDescription{}, notFoundf("%s OI %d VERSION %d not found", family.Kind, oi, version)
		case err != nil:
			return ObjectDescription{}, err
		case probeErr != nil:
			return ObjectDescription{}, probeErr
		default:
			return ObjectDescription{}, fmt.Errorf("%s OI %d VERSION %d read returned no image", strings.ToLower(family.Table), oi, version)
		}
	}
	return modelReadEnvelope(family.Kind, family.Table, image, owned, unsupported)
}

// ModelReadSelectedDescription describes one discoverable family whose typed read
// takes an exact (OI, VERSION), from the identifier and mode a caller lists the
// object with. The family's own discovery projection selects the stored version,
// so a describe request answers for the object `object list` showed and no second
// version rule exists to drift from it. The payload reports the requested mode:
// unlike `<family> describe --oi --version`, a selection did run here.
func (s Store) ModelReadSelectedDescription(ctx context.Context, spec ObjectDiscoverySpec, identifier, mode string) (ObjectDescription, error) {
	s = s.WithMode(mode)
	family, ok := ModelReadFamilyFor(spec.Kind)
	if !ok || family.Table != spec.Table {
		return ObjectDescription{}, fmt.Errorf("object kind %q has no exact-identity model read of %s", spec.Kind, spec.Table)
	}
	if family.Identity != ModelReadIdentityExact {
		return ObjectDescription{}, fmt.Errorf("%s is read by name and mode through %s", family.Table, family.Describe)
	}
	if s.readModel == nil {
		return ObjectDescription{}, fmt.Errorf("%s reads require the shared read model", strings.ToLower(family.Table))
	}
	term, err := selectModelReadIdentity(&spec, identifier)
	if err != nil {
		return ObjectDescription{}, err
	}
	var identities []ObjectSummary
	if term == "" {
		identities, _, err = DiscoverObjects(ctx, s.readModel, spec, "", mode, MaxObjectDiscoveryLimit)
	} else {
		identities, _, err = DiscoverObjectsByExactName(ctx, s.readModel, spec, term, mode, MaxObjectDiscoveryLimit)
	}
	if err != nil {
		return ObjectDescription{}, err
	}
	// The selection answers for the first identity in discovery order, the
	// order `object list` shows.
	if len(identities) > 0 {
		identity := identities[0]
		if identity.Version == nil {
			return ObjectDescription{}, fmt.Errorf("%s OI %d stores no readable VERSION", strings.ToLower(family.Table), identity.OI)
		}
		result, err := s.ModelReadDescription(ctx, family.Kind, identity.OI, *identity.Version)
		if err != nil {
			return ObjectDescription{}, err
		}
		result.Mode = mode
		return result, nil
	}
	label := identifier
	if term == "" {
		label = "OI " + identifier
	}
	return ObjectDescription{}, notFoundf("%s %q not found for mode %q", family.Kind, label, mode)
}

// selectModelReadIdentity narrows a discovery spec to the one object a caller
// named, and returns the name term that is left. A nonzero integer token becomes
// an exact OI predicate, because every other family's read takes a nonzero
// integer as an identity and only the token 0 as a name; a token wider than the
// stored column is absence, not the row whose number wraps into it.
func selectModelReadIdentity(spec *ObjectDiscoverySpec, identifier string) (string, error) {
	oi, err := strconv.ParseInt(strings.TrimSpace(identifier), 10, 64)
	if err != nil || oi == 0 {
		return identifier, nil
	}
	if oi < math.MinInt32 || oi > ModelReadMaxIdentity {
		return "", notFoundf("%s OI %d cannot name a stored row: every identity column holds a signed 32-bit integer, so a wider number would name the row whose value wraps into it", spec.Kind, oi)
	}
	spec.Predicate = rowstore.Predicate{{Column: "OI", Values: []rowstore.Value{rowstore.Int32Value(int32(oi))}}}
	return "", nil
}

// readExactModelImage calls one family's typed read and returns its header row,
// the owned arrays it read, and any owned array the read reports as unsupported.
// Every returned row keeps its stored columns.
func readExactModelImage(ctx context.Context, model *designmodel.Model, table string, oi, version int32) (rowstore.Row, []OwnedRowSet, []UnsupportedOwnedRowSet, error) {
	target := designmodel.ObjectVersion{OI: oi, Version: version}
	switch table {
	case "DICTIONARY":
		details, _, err := model.ReadDictionary(ctx, target)
		if err != nil || details == nil {
			return nil, nil, nil, err
		}
		owned := []OwnedRowSet{{Table: "DICTIONARY_X_ENTRY"}}
		for _, entry := range details.Entries {
			owned[0].Rows = append(owned[0].Rows, storedRowMap(entry.StoredFields()))
		}
		return details.StoredFields(), owned, nil, nil
	case "DLF_KEY":
		row, err := model.ReadDLFKey(ctx, oi, version)
		if err != nil || row == nil {
			return nil, nil, nil, err
		}
		return row, nil, nil, nil
	case "EMPOWER_SETTINGS", "LIVE_SETTINGS":
		settings, _, err := model.LoadInteractiveSettings(ctx, table, target)
		if err != nil || settings == nil {
			return nil, nil, nil, err
		}
		return settings.Image(), settingsOwnedRows(table, settings), nil, nil
	case "LIVE_ACTION", "LIVE_CTOOLBAR", "LIVE_THEME", "LIVE_UINTERFACE":
		image, _, err := model.ReadLiveAuthoring(ctx, table, target)
		if err != nil || image == nil {
			return nil, nil, nil, err
		}
		var owned []OwnedRowSet
		for _, array := range liveAuthoringOwnedTables(table) {
			owned = append(owned, OwnedRowSet{Table: array, Rows: storedRowsMap(image.OwnedRows(array))})
		}
		return image.Header.Image(), owned, nil, nil
	case "APPROVAL_PROC":
		read, err := model.ReadApprovalProcess(ctx, oi, version)
		if err != nil || read == nil {
			return nil, nil, nil, err
		}
		return read.Header, []OwnedRowSet{{Table: "APPROVAL_STEP", Rows: storedRowsMap(read.Steps)}}, nil, nil
	case "COLOR_TABLE":
		read, err := model.ReadColorTable(ctx, oi, version)
		if err != nil || read == nil {
			return nil, nil, nil, err
		}
		return read.Header, []OwnedRowSet{{Table: "COLOR_OVERRIDE", Rows: storedRowsMap(read.Overrides)}}, nil, nil
	case "CONNECTOR", "RECIPIENT_PROFILE", "RESOURCE_PACK", "TAG_SET":
		read, err := readBundleObject(ctx, model, table, oi, version)
		if err != nil || read == nil {
			return nil, nil, nil, err
		}
		owned := make([]OwnedRowSet, 0, len(read.Owned))
		for _, array := range read.Owned {
			owned = append(owned, OwnedRowSet{Table: array.Table, Rows: storedRowsMap(array.Rows)})
		}
		var unsupported []UnsupportedOwnedRowSet
		for _, relation := range read.Unsupported {
			unsupported = append(unsupported, UnsupportedOwnedRowSet{Table: relation.Table, Reason: relation.Reason})
		}
		return read.Header, owned, unsupported, nil
	}
	return nil, nil, nil, fmt.Errorf("model-read family %s has no exact-identity read", table)
}

// readBundleObject calls the typed read of one design-pack family. The four
// reads share one shape, so the table selection is the only per-family code here.
func readBundleObject(ctx context.Context, model *designmodel.Model, table string, oi, version int32) (*designmodel.BundleObjectRead, error) {
	switch table {
	case "CONNECTOR":
		return model.ReadConnector(ctx, oi, version)
	case "RECIPIENT_PROFILE":
		return model.ReadRecipientProfile(ctx, oi, version)
	case "RESOURCE_PACK":
		return model.ReadResourcePack(ctx, oi, version)
	case "TAG_SET":
		return model.ReadTagSet(ctx, oi, version)
	}
	return nil, fmt.Errorf("no design-pack read for %s", table)
}

// liveAuthoringOwnedTables is the roster the live-authoring read itself uses.
func liveAuthoringOwnedTables(table string) []string {
	switch table {
	case "LIVE_CTOOLBAR":
		return []string{"LIVE_CTOOLBTN"}
	case "LIVE_THEME":
		return []string{"LIVE_STYLE"}
	case "LIVE_UINTERFACE":
		return []string{"LDUIN_X_LDACT", "LIVE_VIEW_X_FILTER"}
	}
	return nil
}

// settingsOwnedTables is the declared order of the twelve arrays the
// interactive-settings read loads.
var settingsOwnedTables = []string{
	"_EVENT", "_FILE", "_UPLOAD", "_X_COLORFAM", "_X_FACE", "_X_FONT",
	"_X_GROUP", "_X_LDTHM", "_X_LDUIN", "_X_LSFONT", "_X_OUTDEV", "_X_STYLESHT",
}

func settingsOwnedRows(table string, settings *designmodel.InteractiveSettings) []OwnedRowSet {
	prefix := "LDSET"
	if table == "EMPOWER_SETTINGS" {
		prefix = "EMSET"
	}
	resources := map[string][]rowstore.Row{}
	for _, resource := range settings.Resources {
		resources[resource.Table] = append(resources[resource.Table], resource.Fields())
	}
	result := make([]OwnedRowSet, 0, len(settingsOwnedTables))
	for _, suffix := range settingsOwnedTables {
		name := prefix + suffix
		var rows []rowstore.Row
		switch suffix {
		case "_EVENT":
			rows = settingsEntryRows(settings.Events)
		case "_FILE":
			rows = settingsEntryRows(settings.Files)
		case "_UPLOAD":
			rows = settingsEntryRows(settings.Uploads)
		case "_X_FONT":
			rows = settingsEntryRows(settings.Fonts)
		case "_X_GROUP":
			rows = settingsEntryRows(settings.Groups)
		case "_X_LSFONT":
			rows = settingsEntryRows(settings.LocalFonts)
		default:
			rows = resources[name]
		}
		result = append(result, OwnedRowSet{Table: name, Rows: storedRowsMap(rows)})
	}
	return result
}

// settingsEntryRows projects one typed settings array back to its stored rows.
func settingsEntryRows[T interface{ Fields() rowstore.Row }](items []T) []rowstore.Row {
	rows := make([]rowstore.Row, 0, len(items))
	for _, item := range items {
		rows = append(rows, item.Fields())
	}
	return rows
}

// storedRowsMap converts stored rows to ordered text maps, sorting each set by
// its stored SEQ_NUM so the projection does not depend on read order.
func storedRowsMap(rows []rowstore.Row) []map[string]string {
	result := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		result = append(result, storedRowMap(row))
	}
	sort.SliceStable(result, func(i, j int) bool {
		return modelReadSequence(result[i]) < modelReadSequence(result[j])
	})
	return result
}

func storedRowMap(row rowstore.Row) map[string]string {
	result := make(map[string]string, len(row))
	for column, value := range row {
		text := designmodel.StoredText(value)
		if strings.TrimSpace(text) == "" {
			continue
		}
		result[column] = text
	}
	return result
}

func modelReadSequence(row map[string]string) int64 {
	value, err := strconv.ParseInt(strings.TrimSpace(row["SEQ_NUM"]), 10, 64)
	if err != nil {
		return 0
	}
	return value
}

// modelReadEnvelope builds the shared describe envelope for one exact image.
func modelReadEnvelope(kind, table string, image rowstore.Row, owned []OwnedRowSet, unsupported []UnsupportedOwnedRowSet) (ObjectDescription, error) {
	definition, ok := catalog.Current().Table(table)
	if !ok {
		return ObjectDescription{}, fmt.Errorf("catalog has no table %q", table)
	}
	oi, err := storedInt32(image["OI"])
	if err != nil {
		return ObjectDescription{}, fmt.Errorf("%s row has no readable OI", table)
	}
	version, err := storedInt32(image["VERSION"])
	if err != nil {
		return ObjectDescription{}, fmt.Errorf("%s row has no readable VERSION", table)
	}
	columns := make(map[string]string, len(definition.Columns))
	for _, column := range definition.Columns {
		value, present := image[column.Name]
		if !present {
			continue
		}
		text := designmodel.StoredText(value)
		if strings.TrimSpace(text) == "" {
			continue
		}
		columns[column.Name] = text
	}
	object := ObjectRef{
		Role:           kind,
		DXFElement:     objectRefDXFElement(kind),
		DXFReference:   objectRefDXFReference(kind),
		OI:             int64(oi),
		Version:        int64(version),
		DisplayVersion: displayVersion(int64(version)),
		Name:           columns["NAME"],
	}
	if columns["VERSION_STATUS"] != "" {
		status, parseErr := strconv.ParseInt(columns["VERSION_STATUS"], 10, 64)
		if parseErr == nil {
			object.Status = status
			object.StatusLabel = VersionStatusLabel(status)
		}
	}
	details := &LibraryObject{
		Summary:          object,
		Description:      columns["DESCRIPTION"],
		DXFElement:       supportObjectDXFElement(kind),
		Lifecycle:        modelReadLifecycle(columns),
		HasContent:       columns["CONTENT"] != "",
		ContentBytes:     int64(len(columns["CONTENT"])),
		Owned:            owned,
		UnsupportedOwned: unsupported,
	}
	for _, column := range definition.Columns {
		value, present := columns[column.Name]
		if !present || modelReadHeaderColumns[column.Name] {
			continue
		}
		details.Properties = append(details.Properties, ObjectProperty{
			Name:  supportObjectPropertyName(kind, column.Name),
			Value: value,
		})
	}
	return ObjectDescription{
		Kind:    kind,
		Table:   table,
		Mode:    ModelReadModeExact,
		Object:  object,
		Columns: columns,
		Details: details,
	}, nil
}

func modelReadLifecycle(columns map[string]string) VariableLifecycle {
	lifecycle := VariableLifecycle{
		VersionDescription: columns["VERSION_DESCRIPT"],
		Created:            columns["EDIT_CREATED"],
		CreatedBy:          columns["EDIT_CREATEDBY"],
		EditCount:          columns["EDIT_EDITCOUNT"],
		EditedBy:           columns["EDIT_EDITEDBY"],
		LastEdited:         columns["EDIT_LASTEDITED"],
		SubmittedBy:        columns["VERS_SUBMITTEDBY"],
		Submitted:          columns["VERS_SUBMITTED"],
		ApprovedBy:         columns["VERSION_APPROVEDBY"],
		Approved:           columns["VERSION_APPROVED"],
		CheckoutStatus:     columns["CHECKOUTSTATUS"],
		CheckoutUser:       columns["CHECKOUTUSER"],
		CheckoutDate:       columns["CHECKOUTDATE"],
		QuickfixStatus:     columns["QUICKFIX_STATUS"],
		QuickfixVersion:    columns["QUICKFIX_VERSION"],
	}
	if columns["VERSION_STATUS"] != "" {
		if status, err := strconv.ParseInt(columns["VERSION_STATUS"], 10, 64); err == nil {
			lifecycle.Status = status
			lifecycle.StatusLabel = VersionStatusLabel(status)
		}
	}
	return lifecycle
}

func storedInt32(value rowstore.Value) (int32, error) {
	if value.IsNull() {
		return 0, fmt.Errorf("missing integer")
	}
	if number, ok := value.Int32(); ok {
		return number, nil
	}
	text := designmodel.StoredText(value)
	parsed, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return 0, err
	}
	return int32(parsed), nil
}

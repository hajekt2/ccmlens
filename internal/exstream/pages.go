package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// tableHasColumn answers whether a table stores a column. The column set of each
// table is read once per store, so a walk that asks about the same table for every
// object it reaches pays one schema read rather than one per call - on SQL Server
// each Describe is a round trip.
func (s Store) tableHasColumn(ctx context.Context, table, column string) (bool, error) {
	columns, err := s.tableColumnSet(ctx, table)
	if err != nil {
		return false, err
	}
	return columns[strings.ToUpper(strings.TrimSpace(column))], nil
}

func (s Store) pageDetails(ctx context.Context, object ObjectRef, row map[string]string, mode string, useForContainerDesigns bool) (PageDetails, error) {
	folderPath := ""
	var folderRef *ObjectRef
	if folderOI := parseInt(row["FOLDER_OI"]); folderOI != 0 {
		folders, err := s.folders(ctx)
		if err != nil {
			return PageDetails{}, err
		}
		folderPath = resolveFolderPath(folders, folderOI)
		folderRef = folderObjectRef(folders, folderOI)
	}

	details := PageDetails{
		Summary: PageSummary{
			OI:             object.OI,
			Version:        object.Version,
			DisplayVersion: object.DisplayVersion,
			DXFElement:     "page",
			DXFReference:   "page",
			Name:           object.Name,
			Description:    row["DESCRIPTION"],
			FolderOI:       row["FOLDER_OI"],
			FolderPath:     folderPath,
			Folder:         folderRef,
			TypeCode:       row["MSGPAGETYPE"],
			Type:           pageEnumLabel("MSGPAGETYPE", row["MSGPAGETYPE"]),
		},
		Lifecycle: VariableLifecycle{
			Status:             object.Status,
			StatusLabel:        object.StatusLabel,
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
		Basic: PageBasic{
			TemplateOI:               row["TEMPLATE_OI"],
			PageTemplateOI:           row["PGTEMPLATE_OI"],
			PaperTypeOI:              row["PAPERTYPE_OI"],
			MessageTypeOI:            row["MESSAGETYPE_OI"],
			PaperTypeVariableOI:      row["PAPERTYPE_VAR_OI"],
			StyleSheetOI:             row["STYLESHEET_OI"],
			RuleOI:                   row["RULE_OI"],
			IDVariableOI:             row["ID_VAR_OI"],
			WeightVariableOI:         row["WEIGHT_VAR_OI"],
			WeightSelectionTypeCode:  row["WEIGHT_SEL_TYPE"],
			WeightSelectionType:      paragraphEnumLabel("WEIGHT_SEL_TYPE", row["WEIGHT_SEL_TYPE"]),
			HyperlinkTypeCode:        row["HYPERLINK_TYPE"],
			HyperlinkType:            paragraphEnumLabel("HYPERLINK_TYPE", row["HYPERLINK_TYPE"]),
			HyperlinkVariableOI:      row["HYPERLINK_VAR_OI"],
			HyperlinkOpensWindowCode: row["LINKNEWWINDOW"],
			HyperlinkOpensWindow:     pageEnumLabel("BOOL", row["LINKNEWWINDOW"]),
			URL:                      row["URL"],
			UserIdentifier:           row["USER_ID"],
			EditablePropertyOI:       row["EDITABLE_PROP_OI"],
			OrientationCode:          row["PAGEORIENTATION"],
			Orientation:              pageEnumLabel("PAGEORIENTATION", row["PAGEORIENTATION"]),
			DuplexCode:               row["PAGEDUPLEX"],
			Duplex:                   pageEnumLabel("BOOL", row["PAGEDUPLEX"]),
			PagePlacementCode:        row["PAGEPLACEMENT"],
			PagePlacement:            pageEnumLabel("PAGEPLACEMENT", row["PAGEPLACEMENT"]),
			UseForContainerDesigns:   useForContainerDesigns,
			DefaultBackgroundCode:    row["DEFAULTBACKGROUND"],
			DefaultBackground:        pageEnumLabel("BOOL", row["DEFAULTBACKGROUND"]),
			SizeX:                    row["SIZE_X"],
			SizeY:                    row["SIZE_Y"],
			WidthInches:              pageInches(row["SIZE_X"]),
			HeightInches:             pageInches(row["SIZE_Y"]),
			DesignResolution:         row["DESIGNRES"],
		},
		Flow: PageFlow{
			FlowTypeCode:     row["FLOWTYPE"],
			FlowType:         pageEnumLabel("FLOWTYPE", row["FLOWTYPE"]),
			FlowToPageOI:     row["FLOWTOPAGE_OI"],
			TopFlowMargin:    row["TOPFLOWMARGIN"],
			BottomFlowMargin: row["FLOWMARGIN"],
			CanSplitTextCode: row["CANSPLITTEXT"],
			CanSplitText:     pageEnumLabel("BOOL", row["CANSPLITTEXT"]),
		},
		Interactive: PageInteractive{
			InterviewCode:      row["BINTERVIEW"],
			Interview:          pageEnumLabel("BINTERVIEW", row["BINTERVIEW"]),
			WebFormCode:        row["BWEBFORM"],
			WebForm:            pageEnumLabel("BOOL", row["BWEBFORM"]),
			LiveCaption:        row["LIVECAPTION"],
			LiveHideOptionCode: row["LIVEHIDEOPTION"],
			LiveHideOption:     pageEnumLabel("LIVEHIDEOPTION", row["LIVEHIDEOPTION"]),
			InitFunctionOI:     row["INIT_FUNCTION_OI"],
			ValidateFunctionOI: row["VALIDATE_FUNC_OI"],
		},
		Accessibility: PageAccessibility{
			ReadOptionCode:                  row["TYPE_NAME"],
			ReadOption:                      pageEnumLabel("TYPE_NAME", row["TYPE_NAME"]),
			ReadOrder:                       row["USER_ID"],
			LanguageControlCode:             row["ACCESS_LANG_OPTION"],
			LanguageControl:                 pageEnumLabel("ACCESS_LANG_OPTION", row["ACCESS_LANG_OPTION"]),
			AccessibilityLanguageOptionCode: row["ACCESS_LANG_OPTION"],
			AccessibilityLanguageOption:     pageEnumLabel("ACCESS_LANG_OPTION", row["ACCESS_LANG_OPTION"]),
			LanguageVariableOI:              row["ACCESS_LANG_VAR_OI"],
			AlternateText:                   row["URL"],
			SendDefaultCode:                 row["SENDDEFAULT"],
			SendDefault:                     pageEnumLabel("BOOL", row["SENDDEFAULT"]),
			JurisdictionUseCode:             row["JURISDICTIONUSE"],
			JurisdictionUse:                 pageEnumLabel("JURISDICTIONUSE", row["JURISDICTIONUSE"]),
		},
	}
	var err error
	if oi := parseInt(details.Basic.MessageTypeOI); oi != 0 {
		if details.Basic.MessageTypeName, err = s.lookupNameByOI(ctx, "MESSAGETYPE", oi); err != nil {
			return details, err
		}
	}
	details.Warnings = pageEnumWarnings(row)
	languages, err := s.pageLanguages(ctx, object.OI, object.Version)
	if err != nil {
		return details, err
	}
	details.Languages = languages
	frames, err := s.layoutFrames(ctx, object.OI, object.Version)
	if err != nil {
		return details, err
	}
	details.Frames = frames
	details.Components, err = s.pageContentComponents(ctx, object.OI, object.Version, 1)
	if err != nil {
		return details, err
	}
	details.DecodedContent, err = s.pageContentDecode(ctx, object.OI, object.Version)
	if err != nil {
		return details, err
	}
	details.MetadataValues, err = s.pageComponentMetadataValues(ctx, object.OI, object.Version)
	if err != nil {
		return details, err
	}
	usedAsFlowBy, err := s.pageFlowBackrefs(ctx, object.OI, row["VERSION_STATUS"])
	if err != nil {
		return details, err
	}
	details.UsedAsFlowBy = usedAsFlowBy
	// A page is used by every object that names it, not only by the documents that
	// place it and the banner pages that print over it: the section whose design
	// page it is, the pages and paragraphs whose flow prints it, the output queue
	// and campaign that hold it as their message and the document that names it as
	// its back page all store a pointer at it. pageUsers is that list, and
	// `object where-used --kind page` walks the same one, so the two commands
	// cannot name different users of one page.
	users, _, err := s.pageUsers(ctx, object.OI, mode, nil)
	if err != nil {
		return details, err
	}
	// A row that names the page itself is not a user of it, the way the walk
	// excludes the queried object from its own answer (see whereUsedWalk): a page
	// whose own flow names itself must not publish itself here, and the exclusion
	// runs before the ceiling so a self-reference cannot take a published slot.
	ownUsers := make([]whereUsedUser, 0, len(users))
	for _, user := range users {
		if sameWhereUsedUser(user.kind, user.ref, "page", object) {
			continue
		}
		ownUsers = append(ownUsers, user)
	}
	users, details.UsedByObjectsTruncated = pageUsersWithinCeiling(ownUsers, maxWhereUsedEntries)
	for _, user := range users {
		details.UsedByObjects = append(details.UsedByObjects, user.ref)
	}
	if err := s.enrichPageRefs(ctx, &details); err != nil {
		return details, err
	}
	return details, nil
}

// pageContentDecode is intentionally limited to COMPTYPE 2, 5, 6, 8, 13, 14,
// 19, 37, 38, 39, 40, and 43. Their envelopes are validated by the decoder;
// other page component payloads remain represented by Components' byte-count
// boundary. Types 38, 39, and 40 are the live controls sharing one envelope.
func (s Store) pageContentDecode(ctx context.Context, oi, version int64) (*ContentPayloadOwnerDecode, error) {
	return s.componentContentDecode(ctx, oi, version, 21, pageComponentTypes, componentContentContextPage)
}

// pageTemplateContentDecode reads the components of a page template. They are
// stored like those of a page, under the template's own table number.
func (s Store) pageTemplateContentDecode(ctx context.Context, oi, version int64) (*ContentPayloadOwnerDecode, error) {
	return s.componentContentDecode(ctx, oi, version, 175, pageComponentTypes, componentContentContextPage)
}

var pageComponentTypes = []int64{2, 5, 6, 8, 13, 14, 19, 37, 38, 39, 40, 43}

func (s Store) pageComponentMetadataValues(ctx context.Context, oi, version int64) ([]MetadataValueUse, error) {
	exists, err := s.tableExists(ctx, "MESSAGE_X_COMPMETA")
	if err != nil || !exists {
		return nil, err
	}
	rows, err := s.messageRelationRows(ctx, "MESSAGE_X_COMPMETA", []string{"SEQ_NUM", "REF_OI", "VALUE_TEXT", "VALUE_VARIABLE_OI"}, messageOwnerPredicate(oi, version), []rowstore.OrderTerm{{Column: "SEQ_NUM"}})
	if err != nil {
		return nil, err
	}
	var values []pageComponentMetadataValueRow
	for _, row := range rows {
		seq, err := row.Integer("SEQ_NUM", false)
		if err != nil {
			return nil, err
		}
		ref, err := row.Integer("REF_OI", false)
		if err != nil {
			return nil, err
		}
		values = append(values, pageComponentMetadataValueRow{Seq: seq, MetadataOI: ref, VariableOI: parseInt(row.Text("VALUE_VARIABLE_OI")), ValueText: row.Text("VALUE_TEXT")})
	}
	metadataOIs := make([]int64, 0, len(values))
	variableOIs := make([]int64, 0, len(values))
	for _, value := range values {
		metadataOIs = append(metadataOIs, value.MetadataOI)
		variableOIs = append(variableOIs, value.VariableOI)
	}
	if err := s.prefetchObjectRefs(ctx, "metadata", "METADATA", metadataOIs); err != nil {
		return nil, err
	}
	if err := s.prefetchObjectRefs(ctx, "variable", "E_VARIABLE", variableOIs); err != nil {
		return nil, err
	}

	var result []MetadataValueUse
	for _, value := range values {
		metadata, err := s.lookupObjectRef(ctx, "metadata", "METADATA", "page_component_metadata", value.MetadataOI)
		if err != nil {
			return nil, err
		}
		item := MetadataValueUse{
			Role:              "page_component_metadata",
			OwnerKind:         "page",
			OwnerDXFElement:   "page",
			OwnerDXFReference: "page",
			OwnerOI:           oi,
			OwnerVersion:      version,
			Seq:               value.Seq,
			ValueText:         value.ValueText,
			MetadataOI:        metadata.OI,
			MetadataName:      metadata.Name,
		}
		if value.VariableOI != 0 {
			variable, err := s.lookupObjectRef(ctx, "variable", "E_VARIABLE", "page_component_metadata_value", value.VariableOI)
			if err != nil {
				return nil, err
			}
			if variable.OI != 0 {
				item.ValueVariable = &variable
			}
		}
		result = append(result, item)
	}
	return result, nil
}

// pageComponentMetadataValueRow is one relation row of MESSAGE_X_COMPMETA,
// held while the cursor is closed so the metadata and value variables it names
// can be read in batches rather than one query per row.
type pageComponentMetadataValueRow struct {
	Seq        int64
	MetadataOI int64
	VariableOI int64
	ValueText  string
}

func (s Store) pageLanguages(ctx context.Context, oi, version int64) ([]PageLanguage, error) {
	exists, err := s.tableExists(ctx, "COMPONENT")
	if err != nil || !exists {
		return nil, err
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("MESSAGE languages require the shared read model")
	}
	rows, joined, _, err := s.readModel.MessageLanguages(ctx, oi, version)
	if err != nil {
		return nil, err
	}
	var result []PageLanguage
	var ids []int64
	for _, row := range rows {
		language, err := row.Integer("LANGUAGE_OI", false)
		if err != nil {
			return nil, err
		}
		count, err := row.Integer("component_count", false)
		if err != nil {
			return nil, err
		}
		item := PageLanguage{OI: language, Name: row.Text("language_name"), ComponentCount: count}
		if language == 0 {
			item.Name = "Default"
		} else {
			ids = append(ids, language)
		}
		result = append(result, item)
	}
	if !joined {
		if err := s.prefetchObjectRefs(ctx, "language", "E_LANGUAGE", ids); err != nil {
			return nil, err
		}
		for i := range result {
			if result[i].OI != 0 {
				name, err := s.lookupNameByOI(ctx, "E_LANGUAGE", result[i].OI)
				if err != nil {
					return nil, err
				}
				result[i].Name = name
			}
		}
	}
	return result, nil
}

// layoutFrames answers with the frames of one page.
//
// The frames of a page are a function of its OI and version, so they are read
// once per store and answered from the cache afterwards, and prefetchLayoutFrames
// loads a whole document's pages in one query. Reading them per page would cost
// a round trip for every page an application reaches, which is the dominant
// cost of app state and app diff over ODBC.
func (s Store) layoutFrames(ctx context.Context, oi, version int64) ([]LayoutFrame, error) {
	owner := objectVersion{OI: oi, Version: version}
	if s.cache == nil {
		frames, err := s.loadLayoutFrames(ctx, []objectVersion{owner})
		return frames[objectVersionKey(oi, version)], err
	}
	if frames, ok := s.cachedLayoutFrames(oi, version); ok {
		return frames, nil
	}
	if err := s.prefetchLayoutFrames(ctx, []objectVersion{owner}); err != nil {
		return nil, err
	}
	frames, _ := s.cachedLayoutFrames(oi, version)
	return frames, nil
}

// prefetchLayoutFrames reads the frames of every page it is given that the store
// has not read yet, in bounded batches.
func (s Store) prefetchLayoutFrames(ctx context.Context, owners []objectVersion) error {
	var pending []objectVersion
	seen := map[string]bool{}
	for _, owner := range owners {
		if owner.OI == 0 || owner.Version == 0 {
			continue
		}
		key := objectVersionKey(owner.OI, owner.Version)
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, cached := s.cachedLayoutFrames(owner.OI, owner.Version); cached {
			continue
		}
		pending = append(pending, owner)
	}
	for start := 0; start < len(pending); start += s.batchSize() {
		end := start + s.batchSize()
		if end > len(pending) {
			end = len(pending)
		}
		batch := pending[start:end]
		frames, err := s.loadLayoutFrames(ctx, batch)
		if err != nil {
			return err
		}
		for _, owner := range batch {
			s.cacheLayoutFrames(owner.OI, owner.Version, frames[objectVersionKey(owner.OI, owner.Version)])
		}
	}
	return nil
}

// cachedLayoutFrames answers with a copy, because a caller owns the frames it is
// handed and the next caller for the same page must not see its edits.
func (s Store) cachedLayoutFrames(oi, version int64) ([]LayoutFrame, bool) {
	if s.cache == nil || s.cache.layoutFrames == nil {
		return nil, false
	}
	frames, ok := s.cache.layoutFrames[objectVersionKey(oi, version)]
	if !ok {
		return nil, false
	}
	if len(frames) == 0 {
		return nil, true
	}
	result := make([]LayoutFrame, len(frames))
	copy(result, frames)
	return result, true
}

func (s Store) cacheLayoutFrames(oi, version int64, frames []LayoutFrame) {
	if s.cache == nil {
		return
	}
	if s.cache.layoutFrames == nil {
		s.cache.layoutFrames = map[string][]LayoutFrame{}
	}
	s.cache.layoutFrames[objectVersionKey(oi, version)] = frames
}

func (s Store) loadLayoutFrames(ctx context.Context, owners []objectVersion) (map[string][]LayoutFrame, error) {
	result := map[string][]LayoutFrame{}
	if len(owners) == 0 {
		return result, nil
	}
	exists, err := s.tableExists(ctx, "PAGEFRAME")
	if err != nil || !exists {
		return result, err
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("MESSAGE frames require the shared read model")
	}
	rows, joined, _, err := s.readModel.MessageFrames(ctx, relationOwners(owners))
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		item, key, err := projectMessageFrame(row)
		if err != nil {
			return nil, err
		}
		result[key] = append(result[key], item)
	}
	if !joined {
		if err := s.nameLayoutFrameRefs(ctx, result); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// layoutFrameRefTables are the five names an Access-read page frame carries, each
// from its own table.
var layoutFrameRefTables = []struct {
	kind  string
	table string
	oi    func(*LayoutFrame) int64
	name  func(*LayoutFrame) *string
}{
	{"language", "E_LANGUAGE", func(f *LayoutFrame) int64 { return f.LanguageOI }, func(f *LayoutFrame) *string { return &f.LanguageName }},
	{"message_type", "MESSAGETYPE", func(f *LayoutFrame) int64 { return parseInt(f.MessageTypeOI) }, func(f *LayoutFrame) *string { return &f.MessageTypeName }},
	{"named_flow", "NAMED_FLOW", func(f *LayoutFrame) int64 { return parseInt(f.NamedFlowOI) }, func(f *LayoutFrame) *string { return &f.NamedFlowName }},
	{"template", "E_TEMPLATE", func(f *LayoutFrame) int64 { return parseInt(f.TemplateOI) }, func(f *LayoutFrame) *string { return &f.TemplateName }},
	{"paper_type", "E_PAPERTYPE", func(f *LayoutFrame) int64 { return parseInt(f.PaperTypeOI) }, func(f *LayoutFrame) *string { return &f.PaperTypeName }},
}

// nameLayoutFrameRefs fills the five names the Access read leaves as identities,
// one batch per table, after the cursor that produced the frames is closed.
//
// The join the other dialects use names them in the read itself. Access has no
// such join, so naming them row by row inside the open cursor would cost five
// queries per frame, and on a single-connection profile those cannot run at
// all.
func (s Store) nameLayoutFrameRefs(ctx context.Context, frames map[string][]LayoutFrame) error {
	for _, ref := range layoutFrameRefTables {
		var ois []int64
		for _, owned := range frames {
			for i := range owned {
				ois = append(ois, ref.oi(&owned[i]))
			}
		}
		if err := s.prefetchObjectRefs(ctx, ref.kind, ref.table, ois); err != nil {
			return err
		}
		for _, owned := range frames {
			for i := range owned {
				oi := ref.oi(&owned[i])
				if oi == 0 {
					continue
				}
				name, err := s.lookupNameByOI(ctx, ref.table, oi)
				if err != nil {
					return err
				}
				*ref.name(&owned[i]) = name
			}
		}
	}
	return nil
}

func (s Store) pageFlowBackrefs(ctx context.Context, oi int64, versionStatus string) ([]ObjectRef, error) {
	exists, err := s.tableExists(ctx, "MESSAGE")
	if err != nil || !exists {
		return nil, err
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("MESSAGE flow sources require the shared read model")
	}
	rows, _, err := s.readModel.MessageFlowSources(ctx, oi, versionStatus == "2")
	if err != nil {
		return nil, err
	}
	var result []ObjectRef
	seen := map[int64]bool{}
	for _, row := range rows {
		oi, err := messageReadInteger(row, "OI", true)
		if err != nil {
			return nil, err
		}
		version, err := messageReadInteger(row, "VERSION", true)
		if err != nil {
			return nil, err
		}
		status, err := messageReadInteger(row, "VERSION_STATUS", false)
		if err != nil {
			return nil, err
		}
		if seen[oi] {
			continue
		}
		seen[oi] = true
		result = append(result, ObjectRef{Role: "flow_source_page", OI: oi, Version: version, Name: row.Text("NAME"), Status: status, StatusLabel: VersionStatusLabel(status), DisplayVersion: displayVersion(version)})
	}
	return result, nil
}

// pageDocumentUses reads the documents that place a page.
//
// One body, every dialect. The relation rows are drained first, then the
// documents behind them are resolved in one batch, then resolvePageDocumentUses
// applies them - including a second deduplication, after resolution: two
// relation rows that resolve to the same document version at the same sequence
// are one use.
func (s Store) pageDocumentUses(ctx context.Context, oi int64, mode string) ([]DocumentPageUse, error) {
	exists, err := s.tableExists(ctx, "DOCUMENT_X_MESSAGE")
	if err != nil || !exists {
		return nil, err
	}
	rows, err := s.messageRelationRows(ctx, "DOCUMENT_X_MESSAGE", []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "PAGEPOSITION", "PAGENUMBER", "MAXCOPIES"}, messageReferencePredicate(oi), []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION", Descending: true}, {Column: "SEQ_NUM"}})
	if err != nil {
		return nil, err
	}
	var placements []DocumentPageUse
	seen := map[string]bool{}
	for _, row := range rows {
		owner, err := row.Integer("OWNER_OI", true)
		if err != nil {
			return nil, err
		}
		version, err := row.Integer("OWNER_VERSION", true)
		if err != nil {
			return nil, err
		}
		seq, err := row.Integer("SEQ_NUM", true)
		if err != nil {
			return nil, err
		}
		key := fmt.Sprintf("%d:%d:%d", owner, version, seq)
		if seen[key] {
			continue
		}
		seen[key] = true
		item := DocumentPageUse{DXFElement: "document", DXFReference: "document", DocumentOI: owner, DocumentVersion: version, Seq: seq, PagePosition: row.Text("PAGEPOSITION"), PageNumber: row.Text("PAGENUMBER"), MaxCopies: row.Text("MAXCOPIES")}
		item.PagePositionLabel = documentPagePositionLabel(item.PagePosition)
		placements = append(placements, item)
	}
	return s.resolvePageDocumentUses(ctx, placements, mode)
}

// resolvePageDocumentUses applies the document each placement names, reading
// them all in one batch, and keeps only the placements that belong to the
// document version the entry is labelled with.
//
// OWNER_VERSION is the owning document's own VERSION - the relation carries a
// complete placement set per document version, not a delta - so a row from a
// superseded version says nothing about the resolved one. Keeping those rows
// would report placements the resolved version does not have: a page dropped
// from a document would still show up as used by it, a page moved to another
// sequence would show up twice, and PAGEPOSITION, PAGENUMBER and MAXCOPIES
// would come from the superseded row while the entry claimed the resolved
// version. The forward read matches OWNER_VERSION exactly, so the two
// directions agree.
func (s Store) resolvePageDocumentUses(ctx context.Context, placements []DocumentPageUse, mode string) ([]DocumentPageUse, error) {
	if len(placements) == 0 {
		return nil, nil
	}
	ois := make([]int64, 0, len(placements))
	for _, item := range placements {
		ois = append(ois, item.DocumentOI)
	}
	versions, err := s.latestVersions(ctx, "DOCUMENT", ois, mode)
	if err != nil {
		return nil, err
	}
	documents, err := s.rowsByObjectVersion(ctx, "DOCUMENT", "OI, VERSION, NAME, VERSION_STATUS", versions)
	if err != nil {
		return nil, err
	}
	var result []DocumentPageUse
	seenResolved := map[string]bool{}
	for _, item := range placements {
		row, held := documents[item.DocumentOI]
		if !held || parseInt(row["VERSION"]) != item.DocumentVersion {
			continue
		}
		item.DocumentName = row["NAME"]
		item.Status = parseInt(row["VERSION_STATUS"])
		item.StatusLabel = VersionStatusLabel(item.Status)
		item.DisplayVersion = displayVersion(item.DocumentVersion)
		resolvedKey := fmt.Sprintf("%d:%d:%d", item.DocumentOI, item.DocumentVersion, item.Seq)
		if seenResolved[resolvedKey] {
			continue
		}
		seenResolved[resolvedKey] = true
		result = append(result, item)
	}
	return result, nil
}

// ownerUse is one reverse relation row after resolution, in the neutral shape
// the document and section projections are both built from.
type ownerUse struct {
	OwnerOI      int64
	OwnerVersion int64
	Seq          int64
	Name         string
	Status       int64
}

// ownerObjectUses reads the owners that place an object through a versioned
// relation, keeping only the rows whose OWNER_VERSION is the owner version the
// selected mode resolves to.
//
// The two sides of a relation row are not symmetric, and conflating them is
// what this body exists to prevent. OWNER_VERSION is the owning object's own
// VERSION and each owner version carries a complete placement set, so the owner
// must be matched exactly and never relabelled with its newest version. REF_OI
// carries no version at all, so the reference side has to be resolved, as the
// forward reads do.
//
// The shape is pageDocumentUses': the relation rows are drained and closed
// before the owners they name are read, because resolving inside the open
// cursor needs a second connection per row. documentObjectUses and
// sectionObjectUses share one body over two result types that differ only in
// field naming, and only their projections differ.
func (s Store) ownerObjectUses(ctx context.Context, relationTable, ownerTable string, refOI int64, mode string) ([]ownerUse, error) {
	exists, err := s.tableExists(ctx, relationTable)
	if err != nil || !exists {
		return nil, err
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("owner placement reads require the shared read model")
	}
	rows, _, err := s.readModel.OwnerPlacements(ctx, relationTable, refOI)
	if err != nil {
		return nil, err
	}
	var placements []ownerUse
	seen := map[string]bool{}
	for _, row := range rows {
		values := make([]int64, 3)
		for i, field := range []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM"} {
			if row[field].IsNull() {
				return nil, fmt.Errorf("owner placement requires non-NULL %s", field)
			}
			values[i], err = designmodel.RelationLong(row[field])
			if err != nil {
				return nil, err
			}
		}
		key := fmt.Sprintf("%d:%d:%d", values[0], values[1], values[2])
		if seen[key] {
			continue
		}
		seen[key] = true
		placements = append(placements, ownerUse{OwnerOI: values[0], OwnerVersion: values[1], Seq: values[2]})
	}
	return s.resolveOwnerObjectUses(ctx, ownerTable, placements, mode)
}

// resolveOwnerObjectUses reads the owners in one batch and drops the placements
// that belong to a version the selected mode does not resolve to.
func (s Store) resolveOwnerObjectUses(ctx context.Context, ownerTable string, placements []ownerUse, mode string) ([]ownerUse, error) {
	if len(placements) == 0 {
		return nil, nil
	}
	ois := make([]int64, 0, len(placements))
	for _, item := range placements {
		ois = append(ois, item.OwnerOI)
	}
	versions, err := s.latestVersions(ctx, ownerTable, ois, mode)
	if err != nil {
		return nil, err
	}
	owners, err := s.rowsByObjectVersion(ctx, ownerTable, "OI, VERSION, NAME, VERSION_STATUS", versions)
	if err != nil {
		return nil, err
	}
	var result []ownerUse
	for _, item := range placements {
		row, held := owners[item.OwnerOI]
		if !held || parseInt(row["VERSION"]) != item.OwnerVersion {
			continue
		}
		item.Name = row["NAME"]
		item.Status = parseInt(row["VERSION_STATUS"])
		result = append(result, item)
	}
	return result, nil
}

// placedOwnerUses answers the placements of one object: a walk level that read
// every placement of its objects in one statement hands them over on the shared
// state, and every other answer reads the object's own.
func (s Store) placedOwnerUses(ctx context.Context, relationTable, ownerTable string, refOI int64, mode string, shared *whereUsedLevelRead) ([]ownerUse, error) {
	if shared != nil {
		if placements, held := shared.placements[relationTable]; held {
			return placements[refOI], nil
		}
	}
	return s.ownerObjectUses(ctx, relationTable, ownerTable, refOI, mode)
}

// documentObjectUses reads the documents that place an object.
func (s Store) documentObjectUses(ctx context.Context, relationTable string, refOI int64, mode string, shared *whereUsedLevelRead) ([]DocumentObjectUse, error) {
	uses, err := s.placedOwnerUses(ctx, relationTable, "DOCUMENT", refOI, mode, shared)
	if err != nil || len(uses) == 0 {
		return nil, err
	}
	result := make([]DocumentObjectUse, 0, len(uses))
	for _, use := range uses {
		result = append(result, DocumentObjectUse{
			DXFElement:      "document",
			DXFReference:    "document",
			DocumentOI:      use.OwnerOI,
			DocumentVersion: use.OwnerVersion,
			DisplayVersion:  displayVersion(use.OwnerVersion),
			DocumentName:    use.Name,
			Status:          use.Status,
			StatusLabel:     VersionStatusLabel(use.Status),
			Seq:             use.Seq,
		})
	}
	return result, nil
}

// sectionObjectUses reads the sections that place an object.
func (s Store) sectionObjectUses(ctx context.Context, relationTable string, refOI int64, mode string, shared *whereUsedLevelRead) ([]SectionObjectUse, error) {
	uses, err := s.placedOwnerUses(ctx, relationTable, "SECTION", refOI, mode, shared)
	if err != nil || len(uses) == 0 {
		return nil, err
	}
	result := make([]SectionObjectUse, 0, len(uses))
	for _, use := range uses {
		result = append(result, SectionObjectUse{
			DXFElement:     "section",
			DXFReference:   "section",
			SectionOI:      use.OwnerOI,
			SectionVersion: use.OwnerVersion,
			DisplayVersion: displayVersion(use.OwnerVersion),
			SectionName:    use.Name,
			Status:         use.Status,
			StatusLabel:    VersionStatusLabel(use.Status),
			Seq:            use.Seq,
		})
	}
	return result, nil
}

func (s Store) enrichPageRefs(ctx context.Context, details *PageDetails) error {
	refs := []struct {
		oi     string
		kind   string
		table  string
		role   string
		assign func(ObjectRef)
	}{
		{details.Basic.PaperTypeOI, "paper_type", "E_PAPERTYPE", "paper_type", func(ref ObjectRef) { details.References.PaperType = &ref }},
		{details.Basic.PaperTypeVariableOI, "variable", "E_VARIABLE", "paper_type_variable", func(ref ObjectRef) { details.References.PaperTypeVariable = &ref }},
		{details.Basic.PageTemplateOI, "page_template", "PAGETEMPLATE", "page_template", func(ref ObjectRef) { details.References.PageTemplate = &ref }},
		{details.Basic.TemplateOI, "template", "E_TEMPLATE", "template", func(ref ObjectRef) { details.References.Template = &ref }},
		{details.Basic.StyleSheetOI, "style_sheet", "STYLE_SHEET", "style_sheet", func(ref ObjectRef) { details.References.StyleSheet = &ref }},
		{details.Basic.IDVariableOI, "variable", "E_VARIABLE", "id_variable", func(ref ObjectRef) { details.References.IDVariable = &ref }},
		{details.Basic.HyperlinkVariableOI, "variable", "E_VARIABLE", "hyperlink_variable", func(ref ObjectRef) { details.References.HyperlinkVariable = &ref }},
		{details.Basic.WeightVariableOI, "variable", "E_VARIABLE", "weight_variable", func(ref ObjectRef) { details.References.WeightVariable = &ref }},
		{details.Basic.MessageTypeOI, "message_type", "MESSAGETYPE", "message_type", func(ref ObjectRef) { details.References.MessageType = &ref }},
		{details.Basic.EditablePropertyOI, "editable_property", "EDITABLE_PROPERTY", "editable_property", func(ref ObjectRef) { details.References.EditableProperty = &ref }},
		{details.Flow.FlowToPageOI, "page", "MESSAGE", "flow_to_page", func(ref ObjectRef) { details.References.FlowToPage = &ref }},
		{details.Interactive.InitFunctionOI, "function", "EFUNCTION", "init_function", func(ref ObjectRef) { details.References.InitFunction = &ref }},
		{details.Interactive.ValidateFunctionOI, "function", "EFUNCTION", "validate_function", func(ref ObjectRef) { details.References.ValidateFunction = &ref }},
		{details.Accessibility.LanguageVariableOI, "variable", "E_VARIABLE", "accessibility_language_variable", func(ref ObjectRef) { details.References.LanguageVariable = &ref }},
	}
	for _, item := range refs {
		oi := parseInt(item.oi)
		if oi == 0 {
			continue
		}
		ref, err := s.lookupObjectRef(ctx, item.kind, item.table, item.role, oi)
		if err != nil {
			return err
		}
		item.assign(ref)
	}
	if ruleOI := parseInt(details.Basic.RuleOI); ruleOI != 0 {
		finding, _, err := s.lookupLibraryRule(ctx, ruleOI)
		if err != nil {
			return err
		}
		details.References.Rule = objectRefPtr(ruleFindingRef(finding))
	}
	return nil
}

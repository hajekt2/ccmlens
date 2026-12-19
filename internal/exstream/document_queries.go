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

func (s Store) selectDocument(ctx context.Context, name, mode string) (DocumentVersion, error) {
	if s.readModel == nil {
		return DocumentVersion{}, fmt.Errorf("document reads require the shared read model")
	}
	// A walk over one application asks for the same document headers the batch
	// prefetch has already loaded, and both select the row by name in the same
	// mode, so the cache answers with the row the read would.
	if doc, ok := s.cachedDocumentHeader(name, mode); ok {
		return doc, nil
	}
	return s.readDocumentHeader(ctx, name, mode)
}

// readDocumentHeader selects a document by name in the given mode and records
// the answer for the next caller that asks for it by the same name.
func (s Store) readDocumentHeader(ctx context.Context, name, mode string) (DocumentVersion, error) {
	fields, _, err := s.readModel.SelectDocument(ctx, name, mode)
	if err != nil {
		return DocumentVersion{}, err
	}
	if fields == nil {
		lookupLabel := fmt.Sprintf("%q", name)
		if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi > 0 {
			lookupLabel = fmt.Sprintf("OI %d", oi)
		}
		return DocumentVersion{}, notFoundf("document %s not found for mode %q", lookupLabel, mode)
	}
	doc := projectDocumentVersion(*fields)
	if doc, err = s.enrichDocumentVersion(ctx, doc, mode); err != nil {
		return doc, err
	}
	// The cache is keyed by the name the caller asked with, because that is the
	// key the next caller will ask with. A document stored under another name -
	// a numeric lookup answers an OI - must not overwrite the answer for that
	// other name.
	if s.cache != nil {
		if s.cache.documentHeaders == nil {
			s.cache.documentHeaders = map[string]DocumentVersion{}
		}
		s.cache.documentHeaders[documentHeaderCacheKey(name, mode)] = doc
	}
	return doc, nil
}

// enrichDocumentVersion applies the header enrichment and folder path that
// every document answer carries, and records the result under the name and mode
// the walk selects it by.
func (s Store) enrichDocumentVersion(ctx context.Context, doc DocumentVersion, mode string) (DocumentVersion, error) {
	if err := s.enrichDocumentPropertyRefs(ctx, &doc); err != nil {
		return doc, err
	}
	docs := s.withDocumentFolderPaths(ctx, []DocumentVersion{doc})
	if len(docs) == 1 {
		doc = docs[0]
	}
	return doc, nil
}

func (s Store) enrichDocumentPropertyRefs(ctx context.Context, doc *DocumentVersion) error {
	if oi := parseInt(doc.BackPageOI); oi != 0 {
		ref, err := s.lookupObjectRef(ctx, "page", "MESSAGE", "document_back_page", oi)
		if err != nil {
			return err
		}
		doc.BackPage = &ref
	}
	variableProperties := map[string]bool{
		"paper_type_variable_oi":          true,
		"message_selection_variable_oi":   true,
		"paragraph_selection_variable_oi": true,
		"id_variable_oi":                  true,
	}
	variableNames := map[int64]string{}
	for i := range doc.Properties {
		if !variableProperties[doc.Properties[i].Name] {
			continue
		}
		oi := parseInt(doc.Properties[i].Value)
		if oi == 0 {
			continue
		}
		name, ok := variableNames[oi]
		if !ok {
			var err error
			name, err = s.lookupNameByOI(ctx, "E_VARIABLE", oi)
			if err != nil {
				return err
			}
			variableNames[oi] = name
		}
		if name == "" {
			continue
		}
		doc.Properties[i].Code = doc.Properties[i].Value
		doc.Properties[i].Label = name
	}
	variableRefs := doc.References
	if variableRefs == nil {
		variableRefs = &DocumentReferences{}
	}
	for _, property := range doc.Properties {
		role := ""
		var target **ObjectRef
		switch property.Name {
		case "paper_type_variable_oi":
			role, target = "document_paper_type_variable", &variableRefs.PaperTypeVariable
		case "message_selection_variable_oi":
			role, target = "document_message_include_variable", &variableRefs.MessageIncludeVariable
		case "paragraph_selection_variable_oi":
			role, target = "document_paragraph_include_variable", &variableRefs.ParagraphIncludeVariable
		case "id_variable_oi":
			role, target = "document_id_variable", &variableRefs.IDVariable
		}
		oi := parseInt(property.Value)
		if role == "" || oi == 0 {
			continue
		}
		ref, err := s.lookupObjectRef(ctx, "variable", "E_VARIABLE", role, oi)
		if err != nil {
			return err
		}
		if ref.OI != 0 {
			*target = &ref
		}
	}
	if oi := parseInt(doc.EditablePropertyOI); oi != 0 {
		ref, err := s.lookupObjectRef(ctx, "editable_property", "EDITABLE_PROPERTY", "document_editable_property", oi)
		if err != nil {
			return err
		}
		if ref.OI != 0 {
			variableRefs.EditableProperty = &ref
		}
	}
	if variableRefs.PaperTypeVariable != nil || variableRefs.MessageIncludeVariable != nil || variableRefs.ParagraphIncludeVariable != nil || variableRefs.IDVariable != nil || variableRefs.EditableProperty != nil {
		doc.References = variableRefs
	}
	return nil
}

func (s Store) withFolderPaths(ctx context.Context, items []ApplicationVersion) []ApplicationVersion {
	items, _ = s.withFolderPathsStats(ctx, items)
	return items
}

func (s Store) withFolderPathsStats(ctx context.Context, items []ApplicationVersion) ([]ApplicationVersion, designmodel.LoadStats) {
	folders, stats, err := s.folderInventory(ctx)
	if err != nil || len(folders) == 0 {
		return items, stats
	}
	for i := range items {
		folderOI, err := strconv.ParseInt(items[i].FolderOI, 10, 64)
		if err != nil || folderOI == 0 {
			continue
		}
		items[i].FolderPath = resolveFolderPath(folders, folderOI)
		items[i].Folder = folderObjectRef(folders, folderOI)
	}
	return items, stats
}

func (s Store) withDocumentFolderPaths(ctx context.Context, items []DocumentVersion) []DocumentVersion {
	folders, err := s.folders(ctx)
	if err != nil || len(folders) == 0 {
		return items
	}
	for i := range items {
		folderOI, err := strconv.ParseInt(items[i].FolderOI, 10, 64)
		if err != nil || folderOI == 0 {
			continue
		}
		items[i].FolderPath = resolveFolderPath(folders, folderOI)
		items[i].Folder = folderObjectRef(folders, folderOI)
	}
	return items
}

func (s Store) selectFolderHeader(ctx context.Context, model *designmodel.Model, name string) (*designmodel.FolderHeader, designmodel.LoadStats, error) {
	var pathStats designmodel.LoadStats
	if strings.HasPrefix(strings.TrimSpace(name), "/") {
		oi, stats, err := s.folderOIByPath(ctx, strings.TrimSpace(name))
		pathStats = stats
		if err != nil {
			return nil, pathStats, err
		}
		if oi != 0 {
			name = strconv.FormatInt(oi, 10)
		}
	}
	lookupLabel := name
	var header *designmodel.FolderHeader
	var stats designmodel.LoadStats
	var err error
	if oi := parseInt(name); oi != 0 {
		lookupLabel = "OI " + name
		header, stats, err = model.FolderByOI(ctx, oi)
	} else {
		header, stats, err = model.FolderByName(ctx, name)
	}
	mergeReadStats(&stats, pathStats)
	if err != nil {
		return nil, stats, err
	}
	if header == nil {
		return nil, stats, notFoundf("folder %q not found", lookupLabel)
	}
	return header, stats, nil
}

func (s Store) folderOIByPath(ctx context.Context, path string) (int64, designmodel.LoadStats, error) {
	folders, stats, err := s.folderInventory(ctx)
	if err != nil {
		return 0, stats, err
	}
	for oi := range folders {
		if strings.EqualFold(resolveFolderPath(folders, oi), path) {
			return oi, stats, nil
		}
	}
	return 0, stats, nil
}

func (s Store) folderDetails(ctx context.Context, object ObjectRef, header *designmodel.FolderHeader) (FolderDetails, designmodel.LoadStats, error) {
	folders, stats, err := s.folderInventory(ctx)
	if err != nil {
		return FolderDetails{}, stats, err
	}
	details := FolderDetails{
		Summary: FolderSummary{
			OI:          object.OI,
			DXFElement:  "folder",
			Name:        object.Name,
			Description: header.Description.ReadText(),
			ParentOI:    header.ParentOI.ReadText(),
			Path:        resolveFolderPath(folders, object.OI),
		},
		Lifecycle: VariableLifecycle{
			Created:        header.Created.ReadText(),
			CreatedBy:      header.CreatedBy.ReadText(),
			EditCount:      header.EditCount.ReadText(),
			EditedBy:       header.EditedBy.ReadText(),
			LastEdited:     header.LastEdited.ReadText(),
			CheckoutStatus: header.CheckoutStatus.ReadText(),
			CheckoutUser:   header.CheckoutUser.ReadText(),
			CheckoutDate:   header.CheckoutDate.ReadText(),
		},
		Access: FolderAccess{
			InheritAccessCode:   header.InheritAccess.ReadText(),
			WorldAccessCode:     header.WorldAccess.ReadText(),
			RestrictObjectsCode: header.RestrictObjects.ReadText(),
			ObjectsAllowed:      header.ObjectsAllowed.ReadText(),
			InheritRestrictCode: header.InheritRestrict.ReadText(),
		},
		Project: FolderProject{
			IsProjectCode:  header.IsProject.ReadText(),
			ScheduledStart: header.ScheduledStart.ReadText(),
			ScheduledEnd:   header.ScheduledEnd.ReadText(),
			ActualStart:    header.ActualStart.ReadText(),
			ActualEnd:      header.ActualEnd.ReadText(),
			ProjectManager: header.ProjectManager.ReadText(),
		},
	}
	details.Children = folderChildren(folders, object.OI)
	members, memberStats, err := s.folderMembers(ctx, object.OI)
	mergeReadStats(&stats, memberStats)
	if err != nil {
		return details, stats, err
	}
	details.ContainedRows = len(members)
	details.ObjectCounts = folderObjectCounts(members)
	selectedMembers, err := s.selectFolderMembers(ctx, members)
	if err != nil {
		return details, stats, err
	}
	details.ContainedObjectsCount = len(selectedMembers)
	details.ContainedObjects, details.ContainedObjectsTruncated = folderMembersWithinCeiling(selectedMembers)
	return details, stats, nil
}

func mergeReadStats(target *designmodel.LoadStats, source designmodel.LoadStats) {
	target.Batches += source.Batches
	target.RowsRead += source.RowsRead
	target.Statements += source.Statements
	target.PhysicalSchemaStatements += source.PhysicalSchemaStatements
}

func folderChildren(folders map[int64]FolderInfo, parentOI int64) []FolderChild {
	var result []FolderChild
	for _, folder := range folders {
		if folder.ParentOI != parentOI {
			continue
		}
		result = append(result, FolderChild{
			OI:   folder.OI,
			Name: folder.Name,
			Path: resolveFolderPath(folders, folder.OI),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result
}

// folderMembers reads every stored row the folder holds, preserving candidate-table
// order so callers can count physical rows before selecting one version per object.
func (s Store) folderMembers(ctx context.Context, folderOI int64) ([]FolderObject, designmodel.LoadStats, error) {
	if s.readModel == nil {
		return nil, designmodel.LoadStats{}, fmt.Errorf("folder members require the shared read model")
	}
	members, stats, err := s.readModel.FolderMembers(ctx, folderOI)
	if err != nil {
		return nil, stats, err
	}
	result := make([]FolderObject, 0, len(members))
	for _, member := range members {
		entry := FolderObject{Kind: member.Kind, Table: member.Table, OI: member.OI, Name: member.Name, HasVersion: member.HasVersion}
		if member.HasVersion {
			entry.Version = member.Version
			entry.DisplayVersion = displayVersion(member.Version)
		}
		result = append(result, entry)
	}
	return result, stats, nil
}

func (s Store) selectFolderMembers(ctx context.Context, members []FolderObject) ([]FolderObject, error) {
	owners := map[string][]int64{}
	var tables []string
	for _, member := range members {
		if !member.HasVersion {
			continue
		}
		table := strings.ToUpper(member.Table)
		if _, exists := owners[table]; !exists {
			tables = append(tables, table)
		}
		owners[table] = append(owners[table], member.OI)
	}
	selectedVersions := make(map[string]map[int64]int64, len(tables))
	for _, table := range tables {
		versions, err := s.latestVersions(ctx, table, owners[table], s.mode)
		if err != nil {
			return nil, fmt.Errorf("select %s folder member versions: %w", table, err)
		}
		selectedVersions[table] = versions
	}
	selected := make([]FolderObject, 0, len(members))
	for _, member := range members {
		if member.HasVersion {
			version, exists := selectedVersions[strings.ToUpper(member.Table)][member.OI]
			if !exists || version != member.Version {
				continue
			}
		}
		selected = append(selected, member)
	}
	return selected, nil
}

// folderObjectCounts counts every stored version row by kind. Members arrive
// grouped by kind in candidate order, preserving the established count ordering.
func folderObjectCounts(members []FolderObject) []FolderObjectCount {
	var counts []FolderObjectCount
	for _, member := range members {
		if last := len(counts) - 1; last >= 0 && counts[last].Kind == member.Kind {
			counts[last].Count++
			continue
		}
		counts = append(counts, FolderObjectCount{Kind: member.Kind, Table: member.Table, Count: 1})
	}
	return counts
}

// folderMembersWithinCeiling publishes at most maxWhereUsedEntries selected objects.
// object_counts and contained_rows retain every stored version row; the separate
// contained_objects_count covers every selected object, before the list bound.
// When the selected list exceeds the ceiling, the spread takes entries from each
// kind in turn so it names an object of every kind the mode selected.
func folderMembersWithinCeiling(members []FolderObject) ([]FolderObject, bool) {
	if len(members) <= maxWhereUsedEntries {
		return members, false
	}
	// The members arrive grouped by kind, lowest object number first inside each
	// group, so a group is one run of equal Kind and one cursor per group keeps
	// each kind's entries in that same order.
	starts := []int{0}
	for i := 1; i < len(members); i++ {
		if members[i].Kind != members[i-1].Kind {
			starts = append(starts, i)
		}
	}
	groups := append(starts, len(members)) // group i is members[starts[i]:groups[i+1]]
	next := append([]int(nil), starts...)
	kept := make([]FolderObject, 0, maxWhereUsedEntries)
	for len(kept) < maxWhereUsedEntries {
		progressed := false
		for i := range next {
			if next[i] >= groups[i+1] {
				continue
			}
			kept = append(kept, members[next[i]])
			next[i]++
			progressed = true
			if len(kept) == maxWhereUsedEntries {
				break
			}
		}
		if !progressed {
			break
		}
	}
	return kept, true
}

func (s Store) folders(ctx context.Context) (map[int64]FolderInfo, error) {
	folders, _, err := s.folderInventory(ctx)
	return folders, err
}

func (s Store) folderInventory(ctx context.Context) (map[int64]FolderInfo, designmodel.LoadStats, error) {
	if s.cache != nil && s.cache.foldersLoaded {
		return s.cache.folders, designmodel.LoadStats{}, s.cache.foldersErr
	}
	if s.readModel == nil {
		return nil, designmodel.LoadStats{}, fmt.Errorf("folder inventory requires the shared read model")
	}
	nodes, stats, err := s.readModel.FolderInventory(ctx)
	if err != nil {
		return nil, stats, err
	}
	var result map[int64]FolderInfo
	if nodes != nil {
		result = map[int64]FolderInfo{}
		for _, node := range nodes {
			result[node.OI] = FolderInfo{OI: node.OI, ParentOI: node.ParentOI, Name: node.Name}
		}
	}
	if s.cache != nil {
		s.cache.foldersLoaded, s.cache.folders, s.cache.foldersErr = true, result, err
	}
	return result, stats, err
}

func (s Store) documentApplications(ctx context.Context, documentOI int64, mode string) ([]ApplicationRef, error) {
	if s.dialect.IsAccess() {
		if s.readModel == nil {
			return nil, fmt.Errorf("document reads require the shared read model")
		}
		placements, _, err := s.readModel.DocumentApplicationPlacements(ctx, documentOI)
		if err != nil {
			return nil, err
		}
		var items []ApplicationRef
		for _, placement := range placements {
			items = append(items, ApplicationRef{DXFElement: "application", Seq: placement.Integer("SEQ_NUM"), OI: placement.Integer("OWNER_OI"), Version: placement.Integer("OWNER_VERSION")})
		}
		return s.resolveDocumentApplications(ctx, items, mode)
	}
	return s.applicationOwnerRefs(ctx, "APPL_X_DOCUMENT", documentOI, mode)
}

// resolveDocumentApplications names the application version each placement
// points at, and drops the placements that version does not answer for -
// which, in approved mode, is every placement whose version is not approved and
// is not the fallback version the mode keeps for an application that holds no
// approved version.
//
// The placements arrive in OWNER_OI order, while the other backends get their
// list from the owner join. Both publish the one order the shared model defines
// for application-owner lists - application name compared as bytes, then
// version, then application OI, then the placement's own sequence - so a
// repository and its SQLite conversion print the same `used_by`.
func (s Store) resolveDocumentApplications(ctx context.Context, placements []ApplicationRef, mode string) ([]ApplicationRef, error) {
	if len(placements) == 0 {
		return nil, nil
	}
	owners := make([]objectVersion, 0, len(placements))
	for _, item := range placements {
		owners = append(owners, objectVersion{OI: item.OI, Version: item.Version})
	}
	apps, err := s.applicationRows(ctx, []string{"OI", "VERSION", "NAME", "VERSION_STATUS"}, owners)
	if err != nil {
		return nil, err
	}
	byPair := map[string]ApplicationVersion{}
	for _, app := range apps {
		version := projectApplicationVersion(app)
		byPair[objectVersionKey(version.OI, version.Version)] = version
	}
	kept, err := s.selectedApplicationPlacements(ctx, placements, byPair, mode)
	if err != nil {
		return nil, err
	}
	var items []ApplicationRef
	for _, item := range placements {
		app, held := byPair[objectVersionKey(item.OI, item.Version)]
		if !held || !kept[objectVersionKey(item.OI, item.Version)] {
			continue
		}
		item.Name = app.Name
		item.DisplayVersion = displayVersion(item.Version)
		item.Status = app.Status
		item.StatusLabel = VersionStatusLabel(app.Status)
		items = append(items, item)
	}
	designmodel.SortApplicationOwners(items, func(item ApplicationRef) designmodel.ApplicationOwnerOrder {
		return designmodel.ApplicationOwnerOrder{Name: item.Name, Version: item.Version, OI: item.OI, Seq: item.Seq}
	})
	return items, nil
}

// selectedApplicationPlacements reports which placement versions the mode
// publishes: the version the mode selects for the application, which is what the
// header read answers - the newest stored version in latest mode, and in approved
// mode the approved version or, for an application that holds none, its newest
// stored version. A placement that points at any other version names no user, so
// the list names each application once, as object where-used does.
//
// An approved placement is published without asking; every other placement is
// resolved in one header read per document, the same rule the SQL owner join
// states.
func (s Store) selectedApplicationPlacements(ctx context.Context, placements []ApplicationRef, byPair map[string]ApplicationVersion, mode string) (map[string]bool, error) {
	published := make(map[string]bool, len(placements))
	var asked []int64
	for _, item := range placements {
		app, held := byPair[objectVersionKey(item.OI, item.Version)]
		if !held {
			continue
		}
		if mode == "approved" && app.Status == rowstore.ApprovedVersionStatus {
			published[objectVersionKey(item.OI, item.Version)] = true
			continue
		}
		asked = append(asked, item.OI)
	}
	if len(asked) == 0 {
		return published, nil
	}
	headers, err := s.WithMode(mode).readReferenceHeaders(ctx, "APPLICATION", uniqueInt64s(asked))
	if err != nil {
		return nil, err
	}
	selected := map[int64]int64{}
	for _, header := range headers {
		selected[header.OI] = parseInt(referenceFieldText(header.Fields["VERSION"]))
	}
	for _, item := range placements {
		if item.OI != 0 && item.Version != 0 && selected[item.OI] == item.Version {
			published[objectVersionKey(item.OI, item.Version)] = true
		}
	}
	return published, nil
}

// documentPages reads the pages a document places, in order.
//
// The placement rows and the target page rows are read as batches. The walk
// prefetches every target for the list, so the page targets cost one batched
// read rather than a round trip per page.
func (s Store) documentPages(ctx context.Context, doc DocumentVersion, mode string) ([]DocumentPage, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("document reads require the shared read model")
	}
	placements, err := s.documentPagePlacements(ctx, doc)
	if err != nil {
		return nil, err
	}
	// Drained and closed before the target read, so the batch does not share a
	// connection with an open cursor.
	ois := make([]int64, 0, len(placements))
	for _, item := range placements {
		ois = append(ois, item.RefOI)
	}
	if err := s.prefetchDocumentPageTargets(ctx, ois, mode); err != nil {
		return nil, err
	}
	// The targets are cached above, so walking them again here costs nothing
	// and yields the two things the enrichment loop below would otherwise ask
	// for one page at a time: the (OI, VERSION) owners its frames hang off, and
	// the rules it names. Both have batched readers already - this is the same
	// shape prefetchSectionParagraphRefs uses on the section side.
	frameOwners := make([]objectVersion, 0, len(placements))
	ruleOIs := make([]int64, 0, len(placements))
	for _, item := range placements {
		target, err := s.lookupDocumentPageTarget(ctx, item.RefOI, mode)
		if err != nil {
			return nil, err
		}
		if target.OI != 0 && target.Version != 0 {
			frameOwners = append(frameOwners, objectVersion{OI: target.OI, Version: target.Version})
		}
		appendNonZeroOI(&ruleOIs, target.RuleOI)
	}
	if err := s.prefetchLayoutFrames(ctx, frameOwners); err != nil {
		return nil, err
	}
	// Best effort, exactly as enrichDocumentPageRule already is: it ignores a
	// lookupObjectRef error and falls back to a reference carrying only the
	// rule OI. A repository whose LIBRARYRULE cannot be read still answers
	// with its pages, and turning that optional enrichment into a failed
	// document read would be a harder contract than the per-page path had.
	// Whatever the call did cache is still used; the rest falls back per page.
	_ = s.prefetchObjectRefs(ctx, "rule", "LIBRARYRULE", ruleOIs)
	var items []DocumentPage
	for _, item := range placements {
		target, err := s.lookupDocumentPageTarget(ctx, item.RefOI, mode)
		if err != nil {
			return items, err
		}
		item.PagePositionLabel = documentPagePositionLabel(item.PagePosition)
		item.DXFElement = "page"
		item.DXFReference = "page"
		item.SourceTable = "MESSAGE"
		item.OI = target.OI
		item.Version = target.Version
		item.DisplayVersion = displayVersion(item.Version)
		item.Name = target.Name
		item.Status = target.Status
		item.StatusLabel = VersionStatusLabel(item.Status)
		item.CheckoutStatus = target.CheckoutStatus
		item.CheckoutUser = target.CheckoutUser
		item.Created = target.Created
		item.LastEdited = target.LastEdited
		item.TemplateOI = target.TemplateOI
		item.PageTemplateOI = target.PageTemplateOI
		item.StyleSheetOI = target.StyleSheetOI
		item.RuleOI = firstNonEmpty(target.RuleOI, "0")
		s.enrichDocumentPageRule(ctx, &item)
		item.FlowTypeCode = target.FlowTypeCode
		item.FlowType = pageEnumLabel("FLOWTYPE", item.FlowTypeCode)
		item.FlowToPageOI = target.FlowToPageOI
		item.SizeX = target.SizeX
		item.SizeY = target.SizeY
		item.PageOrientation = target.PageOrientation
		item.DuplexCode = target.DuplexCode
		item.Duplex = pageEnumLabel("BOOL", item.DuplexCode)
		item.ChecksumCode = target.ChecksumCode
		item.Checksum = pageEnumLabel("BOOL", item.ChecksumCode)
		item.PaperTypeOI = target.PaperTypeOI
		item.PaperTypeVariableOI = target.PaperTypeVariableOI
		item.IDVariableOI = target.IDVariableOI
		item.HyperlinkVariableOI = target.HyperlinkVariableOI
		item.AccessibilityLanguageVariableOI = target.AccessibilityLanguageVariableOI
		item.WeightVariableOI = target.WeightVariableOI
		item.InitFunctionOI = target.InitFunctionOI
		item.ValidateFunctionOI = target.ValidateFunctionOI
		item.EditablePropertyOI = target.EditablePropertyOI
		item.WeightSelectionTypeCode = target.WeightSelectionTypeCode
		item.WeightSelectionType = paragraphEnumLabel("WEIGHT_SEL_TYPE", item.WeightSelectionTypeCode)
		item.HyperlinkTypeCode = target.HyperlinkTypeCode
		item.HyperlinkType = paragraphEnumLabel("HYPERLINK_TYPE", item.HyperlinkTypeCode)
		item.HyperlinkOpensWindowCode = target.HyperlinkOpensWindowCode
		item.HyperlinkOpensWindow = pageEnumLabel("BOOL", item.HyperlinkOpensWindowCode)
		item.URL = target.URL
		item.UserIdentifier = target.UserIdentifier
		item.AccessibilityLanguageOptionCode = target.AccessibilityLanguageOptionCode
		item.AccessibilityLanguageOption = pageEnumLabel("ACCESS_LANG_OPTION", item.AccessibilityLanguageOptionCode)
		item.MessageTypeOI = target.MessageTypeOI
		item.PagePlacementCode = target.PagePlacementCode
		item.PagePlacement = pageEnumLabel("PAGEPLACEMENT", item.PagePlacementCode)
		item.RenumberTextCode = target.RenumberTextCode
		item.RenumberText = pageEnumLabel("BOOL", item.RenumberTextCode)
		item.SendDefaultCode = target.SendDefaultCode
		item.SendDefault = pageEnumLabel("BOOL", item.SendDefaultCode)
		item.DefaultBackgroundCode = target.DefaultBackgroundCode
		item.DefaultBackground = pageEnumLabel("BOOL", item.DefaultBackgroundCode)
		item.CanSplitTextCode = target.CanSplitTextCode
		item.CanSplitText = pageEnumLabel("BOOL", item.CanSplitTextCode)
		item.InternetCode = target.InternetCode
		item.Internet = pageEnumLabel("BOOL", item.InternetCode)
		item.JurisdictionUseCode = target.JurisdictionUseCode
		item.JurisdictionUse = documentEnumLabel("JURISDICTIONUSE", item.JurisdictionUseCode)
		item.KeepWithNextCode = target.KeepWithNextCode
		item.KeepWithNext = pageEnumLabel("BOOL", item.KeepWithNextCode)
		item.KeepWithPreviousCode = target.KeepWithPreviousCode
		item.KeepWithPrevious = pageEnumLabel("BOOL", item.KeepWithPreviousCode)
		item.WidowOrphan = target.WidowOrphan
		item.TopFlowMargin = target.TopFlowMargin
		item.BottomFlowMargin = target.BottomFlowMargin
		item.TrackingLevel = target.TrackingLevel
		item.TrackBegin = target.TrackBegin
		item.TrackEnd = target.TrackEnd
		item.FormType = target.FormType
		item.TypeNameCode = target.TypeNameCode
		item.TypeName = paragraphEnumLabel("TYPE_NAME", item.TypeNameCode)
		item.GroupRequiredCode = target.GroupRequiredCode
		item.GroupRequired = pageEnumLabel("BOOL", item.GroupRequiredCode)
		item.RevisionTrackingCode = target.RevisionTrackingCode
		item.RevisionTracking = pageEnumLabel("BOOL", item.RevisionTrackingCode)
		item.UseForCBDOnlyCode = target.UseForCBDOnlyCode
		item.UseForCBDOnly = pageEnumLabel("BOOL", item.UseForCBDOnlyCode)
		item.DesignResolution = target.DesignResolution
		item.AggregateDataCode = target.AggregateDataCode
		item.AggregateData = paragraphEnumLabel("CAN_AGGR", item.AggregateDataCode)
		item.InterviewCode = target.InterviewCode
		item.Interview = pageEnumLabel("BINTERVIEW", item.InterviewCode)
		item.WebFormCode = target.WebFormCode
		item.WebForm = pageEnumLabel("BOOL", item.WebFormCode)
		item.HasContent = target.HasContent
		item.ContentBytes = target.ContentBytes
		item.References, err = s.enrichDocumentPageReferences(ctx, &item)
		if err != nil {
			return items, err
		}
		if item.OI != 0 && item.Version != 0 {
			frames, err := s.layoutFrames(ctx, item.OI, item.Version)
			if err != nil {
				return items, err
			}
			item.Frames = frames
		}
		items = append(items, item)
	}
	return items, nil
}

func (s Store) enrichDocumentPageRule(ctx context.Context, item *DocumentPage) {
	oi := parseInt(item.RuleOI)
	if oi == 0 {
		return
	}
	ref, _ := s.lookupObjectRef(ctx, "rule", "LIBRARYRULE", "usage_rule", oi)
	if ref.OI == 0 {
		ref = ObjectRef{Role: "usage_rule", DXFElement: objectRefDXFElement("rule"), DXFReference: objectRefDXFReference("rule"), OI: oi}
	}
	item.Rule = ref
}

// documentPageRefTarget is one named reference a page row carries.
type documentPageRefTarget struct {
	name   *string
	oi     string
	kind   string
	table  string
	role   string
	assign func(ObjectRef)
}

// documentPageRefTargets is the one place the page reference columns are
// listed. enrichDocumentPageReferences walks it for a single page;
// prefetchDocumentPageRefs walks it across a whole document so the same
// references load in one query per table instead of one per page.
func documentPageRefTargets(item *DocumentPage, refs *DocumentPageReferences) []documentPageRefTarget {
	return []documentPageRefTarget{
		{&item.TemplateName, item.TemplateOI, "template", "E_TEMPLATE", "page_template", func(ref ObjectRef) { refs.Template = &ref }},
		{&item.PageTemplateName, item.PageTemplateOI, "page_template", "PAGETEMPLATE", "page_page_template", func(ref ObjectRef) { refs.PageTemplate = &ref }},
		{&item.StyleSheetName, item.StyleSheetOI, "style_sheet", "STYLE_SHEET", "page_style_sheet", func(ref ObjectRef) { refs.StyleSheet = &ref }},
		{nil, item.RuleOI, "rule", "LIBRARYRULE", "page_usage_rule", func(ref ObjectRef) { refs.Rule = &ref }},
		{&item.FlowToPageName, item.FlowToPageOI, "page", "MESSAGE", "page_flow_to_page", func(ref ObjectRef) { refs.FlowToPage = &ref }},
		{&item.MessageTypeName, item.MessageTypeOI, "message_type", "MESSAGETYPE", "page_message_type", func(ref ObjectRef) { refs.MessageType = &ref }},
		{&item.PaperTypeName, item.PaperTypeOI, "paper_type", "E_PAPERTYPE", "page_paper_type", func(ref ObjectRef) { refs.PaperType = &ref }},
		{nil, item.PaperTypeVariableOI, "variable", "E_VARIABLE", "page_paper_type_variable", func(ref ObjectRef) { refs.PaperTypeVariable = &ref }},
		{nil, item.IDVariableOI, "variable", "E_VARIABLE", "page_id_variable", func(ref ObjectRef) { refs.IDVariable = &ref }},
		{nil, item.HyperlinkVariableOI, "variable", "E_VARIABLE", "page_hyperlink_variable", func(ref ObjectRef) { refs.HyperlinkVariable = &ref }},
		{nil, item.AccessibilityLanguageVariableOI, "variable", "E_VARIABLE", "page_accessibility_language_variable", func(ref ObjectRef) { refs.AccessibilityLanguageVariable = &ref }},
		{nil, item.WeightVariableOI, "variable", "E_VARIABLE", "page_weight_variable", func(ref ObjectRef) { refs.WeightVariable = &ref }},
		{nil, item.InitFunctionOI, "function", "EFUNCTION", "page_init_function", func(ref ObjectRef) { refs.InitFunction = &ref }},
		{nil, item.ValidateFunctionOI, "function", "EFUNCTION", "page_validate_function", func(ref ObjectRef) { refs.ValidateFunction = &ref }},
		{nil, item.EditablePropertyOI, "editable_property", "EDITABLE_PROPERTY", "page_editable_property", func(ref ObjectRef) { refs.EditableProperty = &ref }},
	}
}

func (s Store) enrichDocumentPageReferences(ctx context.Context, item *DocumentPage) (*DocumentPageReferences, error) {
	refs := &DocumentPageReferences{}
	items := documentPageRefTargets(item, refs)
	for _, item := range items {
		if oi := parseInt(item.oi); oi != 0 {
			if item.name != nil {
				name, err := s.lookupNameByOI(ctx, item.table, oi)
				if err != nil {
					return nil, err
				}
				*item.name = name
			}
			ref, err := s.lookupObjectRef(ctx, item.kind, item.table, item.role, oi)
			if err != nil {
				return nil, err
			}
			if ref.OI != 0 {
				item.assign(ref)
			}
		}
	}
	if refs.Template == nil && refs.PageTemplate == nil && refs.StyleSheet == nil && refs.Rule == nil && refs.FlowToPage == nil && refs.MessageType == nil && refs.PaperType == nil && refs.PaperTypeVariable == nil && refs.IDVariable == nil && refs.HyperlinkVariable == nil && refs.AccessibilityLanguageVariable == nil && refs.WeightVariable == nil && refs.InitFunction == nil && refs.ValidateFunction == nil && refs.EditableProperty == nil {
		return nil, nil
	}
	return refs, nil
}

type documentPageTarget struct {
	OI                              int64
	Version                         int64
	Name                            string
	Status                          int64
	CheckoutStatus                  string
	CheckoutUser                    string
	Created                         string
	LastEdited                      string
	TemplateOI                      string
	PageTemplateOI                  string
	StyleSheetOI                    string
	RuleOI                          string
	FlowTypeCode                    string
	FlowToPageOI                    string
	SizeX                           string
	SizeY                           string
	PageOrientation                 string
	DuplexCode                      string
	ChecksumCode                    string
	PaperTypeOI                     string
	PaperTypeVariableOI             string
	IDVariableOI                    string
	HyperlinkVariableOI             string
	AccessibilityLanguageVariableOI string
	WeightVariableOI                string
	InitFunctionOI                  string
	ValidateFunctionOI              string
	EditablePropertyOI              string
	WeightSelectionTypeCode         string
	HyperlinkTypeCode               string
	HyperlinkOpensWindowCode        string
	URL                             string
	UserIdentifier                  string
	AccessibilityLanguageOptionCode string
	MessageTypeOI                   string
	PagePlacementCode               string
	RenumberTextCode                string
	SendDefaultCode                 string
	DefaultBackgroundCode           string
	CanSplitTextCode                string
	InternetCode                    string
	JurisdictionUseCode             string
	KeepWithNextCode                string
	KeepWithPreviousCode            string
	WidowOrphan                     string
	TopFlowMargin                   string
	BottomFlowMargin                string
	TrackingLevel                   string
	TrackBegin                      string
	TrackEnd                        string
	FormType                        string
	TypeNameCode                    string
	GroupRequiredCode               string
	RevisionTrackingCode            string
	UseForCBDOnlyCode               string
	DesignResolution                string
	AggregateDataCode               string
	InterviewCode                   string
	WebFormCode                     string
	HasContent                      bool
	ContentBytes                    int64
}

// lookupDocumentPageTarget reads one MESSAGE row, the latest version of it or
// the approved one, and answers from the store cache once it has.
//
// The read writes its two content-column expressions through the dialect
// helpers and asks the version question the way every engine accepts, which is
// what lets documentPages have a single body.
func (s Store) lookupDocumentPageTarget(ctx context.Context, oi int64, mode string) (documentPageTarget, error) {
	if target, ok := s.cachedDocumentPageTarget(oi, mode); ok {
		return target, nil
	}
	targets, err := s.loadDocumentPageTargets(ctx, []int64{oi}, mode)
	if err != nil {
		return documentPageTarget{}, err
	}
	s.cacheDocumentPageTargets([]int64{oi}, mode, targets)
	return targets[oi], nil
}

// prefetchDocumentPageTargets reads every MESSAGE row it is given that the
// store has not read yet, in bounded batches, ahead of the assembly that needs
// them.
func (s Store) prefetchDocumentPageTargets(ctx context.Context, ois []int64, mode string) error {
	if s.cache == nil {
		return nil
	}
	var pending []int64
	seen := map[int64]bool{}
	for _, oi := range ois {
		if oi == 0 || seen[oi] {
			continue
		}
		seen[oi] = true
		if _, cached := s.cachedDocumentPageTarget(oi, mode); cached {
			continue
		}
		pending = append(pending, oi)
	}
	for start := 0; start < len(pending); start += s.batchSize() {
		end := min(start+s.batchSize(), len(pending))
		batch := pending[start:end]
		targets, err := s.loadDocumentPageTargets(ctx, batch, mode)
		if err != nil {
			return err
		}
		s.cacheDocumentPageTargets(batch, mode, targets)
	}
	return nil
}

func (s Store) cachedDocumentPageTarget(oi int64, mode string) (documentPageTarget, bool) {
	if s.cache == nil || s.cache.pageTargets == nil {
		return documentPageTarget{}, false
	}
	target, ok := s.cache.pageTargets[mode+":"+strconv.FormatInt(oi, 10)]
	return target, ok
}

// cacheDocumentPageTargets records a miss as an empty target, the same answer
// the read gives for an OI the MESSAGE table does not hold.
func (s Store) cacheDocumentPageTargets(ois []int64, mode string, targets map[int64]documentPageTarget) {
	if s.cache == nil {
		return
	}
	if s.cache.pageTargets == nil {
		s.cache.pageTargets = map[string]documentPageTarget{}
	}
	for _, oi := range ois {
		s.cache.pageTargets[mode+":"+strconv.FormatInt(oi, 10)] = targets[oi]
	}
}

// loadDocumentPageTargets reads a batch of MESSAGE rows and keeps the first row
// each OI produces, which the version ordering makes the newest one - the same
// row the single-OI read with TOP 1 returned.
func (s Store) loadDocumentPageTargets(ctx context.Context, ois []int64, mode string) (map[int64]documentPageTarget, error) {
	result := map[int64]documentPageTarget{}
	if len(ois) == 0 {
		return result, nil
	}
	messages, err := s.messageTargets(ctx, documentPageColumns, ois, mode)
	if err != nil {
		return nil, err
	}
	for _, message := range messages {
		oi, version, status, contentBytes, err := messageTargetIntegers(message)
		if err != nil {
			return nil, err
		}
		item := documentPageTarget{OI: oi, Version: version, Status: status, ContentBytes: contentBytes,
			Name: message.Text("NAME"), CheckoutStatus: message.Text("CHECKOUTSTATUS"), CheckoutUser: message.Text("CHECKOUTUSER"), Created: message.Text("EDIT_CREATED"), LastEdited: message.Text("EDIT_LASTEDITED"),
			TemplateOI: message.Text("TEMPLATE_OI"), PageTemplateOI: message.Text("PGTEMPLATE_OI"), StyleSheetOI: message.Text("STYLESHEET_OI"), RuleOI: firstNonEmpty(message.Text("RULE_OI"), "0"), FlowTypeCode: message.Text("FLOWTYPE"), FlowToPageOI: message.Text("FLOWTOPAGE_OI"), SizeX: message.Text("SIZE_X"), SizeY: message.Text("SIZE_Y"), PageOrientation: message.Text("PAGEORIENTATION"), DuplexCode: message.Text("PAGEDUPLEX"), ChecksumCode: message.Text("ENABLECHECKSUM"),
			PaperTypeOI: message.Text("PAPERTYPE_OI"), PaperTypeVariableOI: message.Text("PAPERTYPE_VAR_OI"), IDVariableOI: message.Text("ID_VAR_OI"), HyperlinkVariableOI: message.Text("HYPERLINK_VAR_OI"), AccessibilityLanguageVariableOI: message.Text("ACCESS_LANG_VAR_OI"), WeightVariableOI: message.Text("WEIGHT_VAR_OI"), InitFunctionOI: message.Text("INIT_FUNCTION_OI"), ValidateFunctionOI: message.Text("VALIDATE_FUNC_OI"), EditablePropertyOI: message.Text("EDITABLE_PROP_OI"), WeightSelectionTypeCode: message.Text("WEIGHT_SEL_TYPE"), HyperlinkTypeCode: message.Text("HYPERLINK_TYPE"), HyperlinkOpensWindowCode: message.Text("LINKNEWWINDOW"), URL: message.Text("URL"), UserIdentifier: message.Text("USER_ID"), AccessibilityLanguageOptionCode: message.Text("ACCESS_LANG_OPTION"), MessageTypeOI: message.Text("MESSAGETYPE_OI"),
			PagePlacementCode: message.Text("PAGEPLACEMENT"), RenumberTextCode: message.Text("RENUMBERTEXT"), SendDefaultCode: message.Text("SENDDEFAULT"), DefaultBackgroundCode: message.Text("DEFAULTBACKGROUND"), CanSplitTextCode: message.Text("CANSPLITTEXT"), InternetCode: message.Text("INTERNET"), JurisdictionUseCode: message.Text("JURISDICTIONUSE"), KeepWithNextCode: message.Text("KEEP_NEXT"), KeepWithPreviousCode: message.Text("KEEP_PREV"), WidowOrphan: message.Text("WIDOWORPHAN"), TopFlowMargin: message.Text("TOPFLOWMARGIN"), BottomFlowMargin: message.Text("FLOWMARGIN"), TrackingLevel: message.Text("TRACKINGLEVEL"), TrackBegin: message.Text("TRACKBEGIN"), TrackEnd: message.Text("TRACKEND"), FormType: message.Text("FORMTYPE"), TypeNameCode: message.Text("TYPE_NAME"), GroupRequiredCode: message.Text("GROUP_REQUIRED"), RevisionTrackingCode: message.Text("REV_TRACKING"), UseForCBDOnlyCode: message.Text("USE_FOR_CBD_ONLY"), DesignResolution: message.Text("DESIGNRES"), AggregateDataCode: message.Text("CAN_AGGR"), InterviewCode: message.Text("BINTERVIEW"), WebFormCode: message.Text("BWEBFORM"), HasContent: message.Text(rowstore.MessageContentPresent) == "1",
		}
		if _, held := result[item.OI]; !held {
			result[item.OI] = item
		}
	}
	return result, nil
}

// documentSections reads the sections a document places, in order.
//
// One body serves every dialect. A join whose ON clause carried a correlated
// max(VERSION) subquery would not run on Access, because Jet rejects that
// subquery, and a per-section walk would need a second copy of the assembly.
// loadDocumentSectionTargets settles the version question in SQL every dialect
// accepts - OI in (...) ordered by version, first row per OI - so a join would
// earn nothing.
//
// Prefetching the targets for the whole list turns the walk's round trip per
// section into one batched read, so this body is also the faster of
// the two on SQL Server, where the correlated subquery ran per row.
func (s Store) documentSections(ctx context.Context, doc DocumentVersion, mode string) ([]DocumentSection, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("document reads require the shared read model")
	}
	refs, err := s.documentSectionPlacements(ctx, doc)
	if err != nil {
		return nil, err
	}
	// Drained and closed before the target read, so the batch does not share a
	// connection with an open cursor.
	ois := make([]int64, 0, len(refs))
	for _, ref := range refs {
		ois = append(ois, ref.refOI)
	}
	if err := s.prefetchDocumentSectionTargets(ctx, ois, mode); err != nil {
		return nil, err
	}
	var items []DocumentSection
	for _, ref := range refs {
		target, err := s.lookupDocumentSectionTarget(ctx, ref.refOI, mode)
		if err != nil {
			return items, err
		}
		items = append(items, documentSectionFromTarget(ref.seq, ref.refOI, target))
	}
	return items, nil
}

// sectionChildRef is one SECTION_X_SECTION row: the child a section places and
// where in its order it sits.
type sectionChildRef struct {
	seq   int64
	refOI int64
}

func (s Store) sectionChildSections(ctx context.Context, section DocumentSection, mode string) ([]DocumentSection, error) {
	refs, err := s.sectionChildRefs(ctx, section)
	if err != nil {
		return nil, err
	}
	var items []DocumentSection
	for _, ref := range refs {
		target, err := s.lookupDocumentSectionTarget(ctx, ref.refOI, mode)
		if err != nil {
			return items, err
		}
		items = append(items, documentSectionFromTarget(ref.seq, ref.refOI, target))
	}
	return items, nil
}

// sectionChildRefs answers with the child rows of one section, reading them
// once per store and from the cache afterwards.
func (s Store) sectionChildRefs(ctx context.Context, section DocumentSection) ([]sectionChildRef, error) {
	if refs, ok := s.cachedSectionChildRefs(section.OI, section.Version); ok {
		return refs, nil
	}
	owners := []objectVersion{{OI: section.OI, Version: section.Version}}
	if s.cache == nil {
		refs, err := s.loadSectionChildRefs(ctx, owners)
		return refs[objectVersionKey(section.OI, section.Version)], err
	}
	if err := s.prefetchSectionChildRefs(ctx, owners); err != nil {
		return nil, err
	}
	refs, _ := s.cachedSectionChildRefs(section.OI, section.Version)
	return refs, nil
}

// prefetchSectionChildRefs reads the child rows of a whole level of sections at
// once, ahead of the descent into them.
func (s Store) prefetchSectionChildRefs(ctx context.Context, owners []objectVersion) error {
	if s.cache == nil {
		return nil
	}
	var pending []objectVersion
	seen := map[string]bool{}
	for _, owner := range owners {
		key := objectVersionKey(owner.OI, owner.Version)
		if owner.OI == 0 || owner.Version == 0 || seen[key] {
			continue
		}
		seen[key] = true
		if _, cached := s.cachedSectionChildRefs(owner.OI, owner.Version); cached {
			continue
		}
		pending = append(pending, owner)
	}
	for start := 0; start < len(pending); start += s.batchSize() {
		end := min(start+s.batchSize(), len(pending))
		batch := pending[start:end]
		refs, err := s.loadSectionChildRefs(ctx, batch)
		if err != nil {
			return err
		}
		if s.cache.sectionChildRefs == nil {
			s.cache.sectionChildRefs = map[string][]sectionChildRef{}
		}
		for _, owner := range batch {
			key := objectVersionKey(owner.OI, owner.Version)
			s.cache.sectionChildRefs[key] = refs[key]
		}
	}
	return nil
}

func (s Store) cachedSectionChildRefs(oi, version int64) ([]sectionChildRef, bool) {
	if s.cache == nil || s.cache.sectionChildRefs == nil {
		return nil, false
	}
	refs, ok := s.cache.sectionChildRefs[objectVersionKey(oi, version)]
	return refs, ok
}

// loadSectionChildRefs reads the child rows of a batch of sections.
//
// Every stored child of a section is read: SECTION_X_SECTION rows are keyed by
// (OWNER_OI, OWNER_VERSION, SEQ_NUM), so a section that places more than a
// hundred sub-sections has one row per sub-section and the walk has to see all
// of them instead of keeping a hundred highest-numbered rows.
func (s Store) loadSectionChildRefs(ctx context.Context, owners []objectVersion) (map[string][]sectionChildRef, error) {
	result := map[string][]sectionChildRef{}
	if len(owners) == 0 {
		return result, nil
	}
	exists, err := s.tableExists(ctx, "SECTION_X_SECTION")
	if err != nil || !exists {
		return result, err
	}
	rows, err := s.readRelationRows(ctx, designmodel.RelationRead{Table: "SECTION_X_SECTION", Owners: relationOwners(owners), WithVersion: true, Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION"}, {Column: "SEQ_NUM"}}})
	if err != nil {
		return result, err
	}
	for _, row := range rows {
		values := make([]int64, 4)
		for i, field := range []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "REF_OI"} {
			values[i], err = designmodel.RelationLong(row[field])
			if err != nil {
				return result, err
			}
		}
		if row["REF_OI"].IsNull() || values[3] == 0 {
			continue
		}
		key := objectVersionKey(values[0], values[1])
		result[key] = append(result[key], sectionChildRef{seq: values[2], refOI: values[3]})
	}
	return result, nil
}

func documentSectionFromTarget(seq, refOI int64, target documentSectionTarget) DocumentSection {
	item := DocumentSection{
		Seq:                   seq,
		RefOI:                 refOI,
		OI:                    target.OI,
		DXFElement:            "section",
		Version:               target.Version,
		DisplayVersion:        displayVersion(target.Version),
		Name:                  target.Name,
		Description:           target.Description,
		Status:                target.Status,
		StatusLabel:           VersionStatusLabel(target.Status),
		CheckoutStatus:        target.CheckoutStatus,
		CheckoutUser:          target.CheckoutUser,
		Created:               target.Created,
		LastEdited:            target.LastEdited,
		RuleOI:                target.RuleOI,
		DesignPageOI:          target.DesignPageOI,
		FlowTargetTypeCode:    target.FlowTargetTypeCode,
		FlowTargetType:        sectionEnumLabel("FLOWTARGETTYPE", target.FlowTargetTypeCode),
		JurisdictionUseCode:   target.JurisdictionUseCode,
		JurisdictionUse:       sectionEnumLabel("JURISDICTIONUSE", target.JurisdictionUseCode),
		NamedFlowOI:           target.NamedFlowOI,
		MessageTypeOI:         target.MessageTypeOI,
		EditablePropertyOI:    target.EditablePropertyOI,
		FrameUsageCode:        target.FrameUsageCode,
		FrameUsage:            sectionEnumLabel("FRAMEUSAGE", target.FrameUsageCode),
		DataSectionUseCode:    target.DataSectionUseCode,
		DataSectionUse:        sectionEnumLabel("DATASECTIONUSE", target.DataSectionUseCode),
		DataSectionName:       target.DataSectionName,
		AggregateBoundaryCode: target.AggregateBoundaryCode,
		AggregateBoundary:     sectionEnumLabel("AGGR_GROUP", target.AggregateBoundaryCode),
		CanAggregateCode:      target.CanAggregateCode,
		CanAggregate:          sectionEnumLabel("CAN_AGGREGATE", target.CanAggregateCode),
		HasContent:            target.HasContent,
		ContentBytes:          target.ContentBytes,
		MaxAllowedParas:       target.MaxAllowedParas,
		SectionNameNode:       target.SectionNameNode,
	}
	return item
}

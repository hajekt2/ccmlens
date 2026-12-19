package exstream

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

// batchStride is how many objects one batched read names per query.
//
// It is a stride, not a cap: it changes how many round trips a read costs and
// must not change the answer. The result caps elsewhere in this package are
// also spelled 50 and are a different thing entirely - raising one of those
// changes what a where-used list shows.
//
// 500 rather than 50 because the round trip is the cost on a repository
// reached over the network. SQL Server takes 2100 parameters per statement and
// the widest predicate here binds three per object, so 500 is 1500 and leaves
// headroom. Jet has no documented limit and fails a long predicate with "Query
// is too complex", so Access keeps the smaller value.
const batchStride = 500

const accessBatchStride = 50

// batchSize resolves the stride for this store's dialect.
func (s Store) batchSize() int {
	if s.dialect.IsAccess() {
		return accessBatchStride
	}
	return batchStride
}

type contentOwnerVersion = designmodel.ComponentOwner

type contentLocatedOwner struct {
	Owner    contentOwnerVersion
	Location ContentTextLocation
}

type contentHierarchyObject struct {
	Name    string
	OI      int64
	Version int64
	Seq     int64
}

type contentRelationRef struct {
	Seq   int64
	RefOI int64
}

type contentLibraryRow struct {
	Object        contentHierarchyObject
	ComponentType int64
	Payload       []byte
}

// contentLibraryPlacement is one COMPTYPE 19 row: the library component it
// names and the position in its owner's component list where it is drawn.
type contentLibraryPlacement struct {
	OI         int64
	LanguageOI int64
	Seq        int64
}

type contentApplicationBatch struct {
	owners      []contentLocatedOwner
	rows        map[contentOwnerVersion][]contentPayloadRow
	libraryRefs map[contentOwnerVersion][]contentLibraryPlacement
	libraryRows map[int64]contentLibraryRow
}

func (source storeContentPayloadSource) loadContentOwners(ctx context.Context, scope contentPayloadScope, owners []contentLocatedOwner) (contentApplicationBatch, error) {
	batch := contentApplicationBatch{
		owners:      owners,
		rows:        map[contentOwnerVersion][]contentPayloadRow{},
		libraryRefs: map[contentOwnerVersion][]contentLibraryPlacement{},
		libraryRows: map[int64]contentLibraryRow{},
	}
	directOwners := make([]contentOwnerVersion, 0, len(owners))
	for _, owner := range owners {
		directOwners = append(directOwners, owner.Owner)
	}
	if err := source.store.loadContentOwnerRows(ctx, directOwners, []int64{5, 14, 15, 37}, batch.rows); err != nil {
		return contentApplicationBatch{}, err
	}
	if err := source.store.loadContentLibraryRefs(ctx, directOwners, batch.libraryRefs); err != nil {
		return contentApplicationBatch{}, err
	}

	pending := contentReferencedLibraryOIs(directOwners, batch.libraryRefs, nil)
	loaded := map[int64]bool{}
	for len(pending) > 0 {
		libraryRows, err := source.store.contentLibraryRows(ctx, pending, scope.Mode)
		if err != nil {
			return contentApplicationBatch{}, err
		}
		libraryOwners := make([]contentOwnerVersion, 0, len(pending))
		for _, oi := range pending {
			row, ok := libraryRows[oi]
			if !ok || row.Object.OI == 0 || row.Object.Version == 0 {
				return contentApplicationBatch{}, fmt.Errorf("library_component %q not found for mode %q", "OI "+strconv.FormatInt(oi, 10), scope.Mode)
			}
			loaded[oi] = true
			batch.libraryRows[oi] = row
			libraryOwners = append(libraryOwners, contentOwnerVersion{OI: oi, Version: row.Object.Version, TN: 87})
		}
		if err := source.store.loadContentOwnerRows(ctx, libraryOwners, []int64{5, 14, 37}, batch.rows); err != nil {
			return contentApplicationBatch{}, err
		}
		if err := source.store.loadContentLibraryRefs(ctx, libraryOwners, batch.libraryRefs); err != nil {
			return contentApplicationBatch{}, err
		}
		pending = contentReferencedLibraryOIs(libraryOwners, batch.libraryRefs, loaded)
	}
	return batch, nil
}

func (batch contentApplicationBatch) visit(visit func(contentPayloadRow) error,
	visitCycle func(ContentTextLocation) error) error {

	for _, located := range batch.owners {
		if err := batch.visitOwnerRows(located.Owner, located.Location, nil, visit); err != nil {
			return err
		}
		for _, placement := range batch.libraryRefs[located.Owner] {
			if err := batch.visitLibrary(placement, located.Location, nil, map[int64]bool{}, visit, visitCycle); err != nil {
				return err
			}
		}
	}
	return nil
}

func (batch contentApplicationBatch) visitOwnerRows(owner contentOwnerVersion, location ContentTextLocation,
	placements []contentPlacement, visit func(contentPayloadRow) error) error {

	for _, stored := range batch.rows[owner] {
		row := stored
		row.Location = location
		row.Placements = placements
		if err := visit(row); err != nil {
			return err
		}
	}
	return nil
}

// A library component's own CONTENT is read whatever its COMPTYPE is.
//
// A library component stores its drawing in two places. Its COMPONENT rows hold
// the children it draws, and its own LIBRARYCOMPONENT.CONTENT holds the
// structure that draws them. For a COMPTYPE 5 component the wording lives in the
// table in its own CONTENT; for a COMPTYPE 14 component the wording lives in the
// text component in its own CONTENT and its COMPONENT rows hold only the images
// beside it.
//
// So there is no type list here. A type this build cannot decode arrives as an
// undecodable row, which the accounting counts and the object declares; left out
// of the walk it would arrive as nothing at all, which is the one thing this
// contract exists to prevent.

func (batch contentApplicationBatch) visitLibrary(placement contentLibraryPlacement, parent ContentTextLocation,
	parentPlacements []contentPlacement, seen map[int64]bool, visit func(contentPayloadRow) error,
	visitCycle func(ContentTextLocation) error) error {

	oi := placement.OI
	row := batch.libraryRows[oi]
	library := ContentObjectLocation{Name: row.Object.Name, OI: oi, Version: row.Object.Version}
	location := parent
	location.Libraries = append(append([]ContentObjectLocation(nil), parent.Libraries...), library)
	location.OwnerKind = "library_component"
	placements := append(append([]contentPlacement(nil), parentPlacements...),
		contentPlacement{LanguageOI: placement.LanguageOI, Seq: placement.Seq})
	if seen[oi] {
		// The closing placement is an event of its own. Returning without
		// reporting it makes the composed builder see a finite prefix and publish
		// that prefix as the whole stream.
		if visitCycle != nil {
			return visitCycle(location)
		}
		return nil
	}
	seen[oi] = true
	defer delete(seen, oi)

	if len(row.Payload) > 0 {
		if err := visit(contentPayloadRow{
			Location: location, OwnerOI: oi, OwnerVersion: row.Object.Version,
			ComponentType: row.ComponentType, OwnerTable: "LIBRARYCOMPONENT", OwnerTN: 87,
			DirectLibrary: true, Payload: row.Payload, Placements: placements,
		}); err != nil {
			return err
		}
	}
	owner := contentOwnerVersion{OI: oi, Version: row.Object.Version, TN: 87}
	if err := batch.visitOwnerRows(owner, location, placements, visit); err != nil {
		return err
	}
	for _, nested := range batch.libraryRefs[owner] {
		if err := batch.visitLibrary(nested, location, placements, seen, visit, visitCycle); err != nil {
			return err
		}
	}
	return nil
}

func contentReferencedLibraryOIs(owners []contentOwnerVersion, refs map[contentOwnerVersion][]contentLibraryPlacement, loaded map[int64]bool) []int64 {
	seen := map[int64]bool{}
	var result []int64
	for _, owner := range uniqueContentOwners(owners) {
		for _, placement := range refs[owner] {
			if placement.OI == 0 || seen[placement.OI] || loaded[placement.OI] {
				continue
			}
			seen[placement.OI] = true
			result = append(result, placement.OI)
		}
	}
	return result
}

func (source storeContentPayloadSource) contentApplicationOwners(ctx context.Context, scope contentPayloadScope) ([]contentLocatedOwner, error) {
	app := ApplicationVersion{OI: scope.Application.OI, Version: scope.Application.Version, Name: scope.Application.Name}
	documents, err := source.store.graphObjects(ctx, "APPL_X_DOCUMENT", "DOCUMENT", app, scope.Mode)
	if err != nil {
		return nil, err
	}
	documentOwners := make([]objectVersion, 0, len(documents))
	for _, document := range documents {
		if document.OI != 0 && document.Version != 0 {
			documentOwners = append(documentOwners, objectVersion{OI: document.OI, Version: document.Version})
		}
	}
	appOwner := objectVersion{OI: app.OI, Version: app.Version}
	campaignMessages, err := source.store.campaignMessageLocations(ctx, []objectVersion{appOwner}, scope.Mode)
	if err != nil {
		return nil, err
	}
	pages, err := source.store.contentRelatedObjects(ctx, "DOCUMENT_X_MESSAGE", "MESSAGE", documentOwners, scope.Mode, 0)
	if err != nil {
		return nil, err
	}
	rootSections, err := source.store.contentRelatedObjects(ctx, "DOCUMENT_X_SECTION", "SECTION", documentOwners, scope.Mode, 0)
	if err != nil {
		return nil, err
	}
	paragraphs, childSections, err := source.store.contentSectionRelations(ctx, rootSections, scope.Mode)
	if err != nil {
		return nil, err
	}

	var result []contentLocatedOwner
	for _, document := range documents {
		if document.OI == 0 || document.Version == 0 {
			continue
		}
		documentLocation := ContentObjectLocation{Name: document.Name, OI: document.OI, Version: document.Version, Seq: document.Seq}
		documentKey := objectVersion{OI: document.OI, Version: document.Version}
		for _, page := range pages[documentKey] {
			if page.OI == 0 || page.Version == 0 {
				continue
			}
			pageLocation := contentObjectLocation(page)
			result = append(result, contentLocatedOwner{
				Owner:    contentOwnerVersion{OI: page.OI, Version: page.Version, TN: 21},
				Location: ContentTextLocation{Application: scope.Application, Document: &documentLocation, Page: &pageLocation, OwnerKind: "page"},
			})
		}
		seen := map[objectVersion]bool{}
		for _, section := range rootSections[documentKey] {
			appendContentSectionOwners(scope, documentLocation, section, nil, seen, paragraphs, childSections, &result)
		}
	}
	appendCampaignMessageOwners(scope.Application, campaignMessages[appOwner], &result)
	// The application's design views name container designs, not pages, so they
	// add no text owners here; see the note in content_search_owners.go.
	return result, nil
}

// campaignMessageLocations names the messages each application's campaigns draw,
// keyed by application and in relation order.
//
// CAMPAIGN_X_MESSAGE is the only edge from an application's campaigns to wording,
// and the application content tree already follows it, so `app content-tree` named
// these messages while the content walk did not read them. The campaigns are read
// with the same relation read the document walk issues, so every backend answers
// one statement, and each message's version comes from the mode selection the
// target read already performs.
//
// One application can reach the same message twice: it can name one campaign on two
// APPL_X_CAMPAIGN rows, or two of its campaigns can draw the same message. A
// campaign-drawn location names the application and the message and nothing else, so
// the second edge would emit a byte-identical item over a payload row already
// counted, not a second path. Each message is therefore kept once per application,
// in first-seen relation order, on the identity this walk already keys owners by.
func (s Store) campaignMessageLocations(ctx context.Context, apps []objectVersion, mode string) (map[objectVersion][]contentHierarchyObject, error) {
	apps = uniqueObjectVersions(apps)
	if len(apps) == 0 {
		return nil, nil
	}
	campaigns, err := s.contentRelatedObjects(ctx, "APPL_X_CAMPAIGN", "CAMPAIGN", apps, mode, 0)
	if err != nil {
		return nil, err
	}
	var campaignOwners []objectVersion
	for _, app := range apps {
		for _, campaign := range campaigns[app] {
			if campaign.OI != 0 && campaign.Version != 0 {
				campaignOwners = append(campaignOwners, objectVersion{OI: campaign.OI, Version: campaign.Version})
			}
		}
	}
	messages, err := s.contentRelatedObjects(ctx, "CAMPAIGN_X_MESSAGE", "MESSAGE", uniqueObjectVersions(campaignOwners), mode, 0)
	if err != nil {
		return nil, err
	}
	result := map[objectVersion][]contentHierarchyObject{}
	for _, app := range apps {
		if owned := campaignMessagesOfOneApplication(campaigns, messages, app); len(owned) > 0 {
			result[app] = owned
		}
	}
	return result, nil
}

// campaignMessagesOfOneApplication lists the messages one application's campaigns
// draw, in first-seen relation order, keeping each message once however many of
// those campaigns name it. The identity is the one this walk keys owners by: the
// message OI at the version the selected mode resolves.
func campaignMessagesOfOneApplication(campaigns, messages map[objectVersion][]contentHierarchyObject, app objectVersion) []contentHierarchyObject {
	seen := map[objectVersion]bool{}
	var owned []contentHierarchyObject
	for _, campaign := range campaigns[app] {
		if campaign.OI == 0 || campaign.Version == 0 {
			continue
		}
		for _, message := range messages[objectVersion{OI: campaign.OI, Version: campaign.Version}] {
			key := objectVersion{OI: message.OI, Version: message.Version}
			if message.OI == 0 || message.Version == 0 || seen[key] {
				continue
			}
			seen[key] = true
			owned = append(owned, message)
		}
	}
	return owned
}

// appendCampaignMessageOwners appends one application's campaign-drawn messages
// as text owners. Both content walks call this, so the per-application walk and
// the repository-wide walk report the same owners in the same order.
func appendCampaignMessageOwners(application ContentObjectLocation, messages []contentHierarchyObject, result *[]contentLocatedOwner) {
	for _, message := range messages {
		if message.OI == 0 || message.Version == 0 {
			continue
		}
		messageLocation := contentObjectLocation(message)
		*result = append(*result, contentLocatedOwner{
			Owner:    contentOwnerVersion{OI: message.OI, Version: message.Version, TN: 21},
			Location: ContentTextLocation{Application: application, Message: &messageLocation, OwnerKind: "message"},
		})
	}
}

func appendContentSectionOwners(scope contentPayloadScope, document ContentObjectLocation, section contentHierarchyObject, parents []ContentObjectLocation, seen map[objectVersion]bool, paragraphs, children map[objectVersion][]contentHierarchyObject, result *[]contentLocatedOwner) {
	key := objectVersion{OI: section.OI, Version: section.Version}
	if section.OI == 0 || section.Version == 0 || seen[key] {
		return
	}
	seen[key] = true
	path := append(append([]ContentObjectLocation(nil), parents...), contentObjectLocation(section))
	for _, paragraph := range paragraphs[key] {
		if paragraph.OI == 0 || paragraph.Version == 0 {
			continue
		}
		paragraphLocation := contentObjectLocation(paragraph)
		*result = append(*result, contentLocatedOwner{
			Owner:    contentOwnerVersion{OI: paragraph.OI, Version: paragraph.Version, TN: 21},
			Location: ContentTextLocation{Application: scope.Application, Document: &document, Sections: path, Paragraph: &paragraphLocation, OwnerKind: "paragraph"},
		})
	}
	for _, child := range children[key] {
		appendContentSectionOwners(scope, document, child, path, seen, paragraphs, children, result)
	}
}

func contentObjectLocation(value contentHierarchyObject) ContentObjectLocation {
	return ContentObjectLocation{Name: value.Name, OI: value.OI, Version: value.Version, Seq: value.Seq}
}

func (s Store) contentSectionRelations(ctx context.Context, roots map[objectVersion][]contentHierarchyObject, mode string) (map[objectVersion][]contentHierarchyObject, map[objectVersion][]contentHierarchyObject, error) {
	paragraphs := map[objectVersion][]contentHierarchyObject{}
	children := map[objectVersion][]contentHierarchyObject{}
	var current []contentHierarchyObject
	for _, values := range roots {
		current = append(current, values...)
	}
	loaded := map[objectVersion]bool{}
	for len(current) > 0 {
		var owners []objectVersion
		for _, section := range current {
			key := objectVersion{OI: section.OI, Version: section.Version}
			if section.OI == 0 || section.Version == 0 || loaded[key] {
				continue
			}
			loaded[key] = true
			owners = append(owners, key)
		}
		if len(owners) == 0 {
			break
		}
		levelParagraphs, err := s.contentRelatedObjects(ctx, "SECTION_X_PARA", "MESSAGE", owners, mode, 0)
		if err != nil {
			return nil, nil, err
		}
		for owner, values := range levelParagraphs {
			paragraphs[owner] = values
		}
		exists, err := s.tableExists(ctx, "SECTION_X_SECTION")
		if err != nil {
			return nil, nil, err
		}
		if !exists {
			break
		}
		// Every child section, with no per-owner cap. A cap of 100 children per
		// section would silently truncate the walk, so a section with more than a hundred
		// subsections would leave the paragraphs under the later ones unreachable and the
		// wording an application actually draws would be reported as wording no
		// application draws. The read is batched by owner stride, and the rows are
		// bounded by what the repository stores.
		levelChildren, err := s.contentRelatedObjects(ctx, "SECTION_X_SECTION", "SECTION", owners, mode, 0)
		if err != nil {
			return nil, nil, err
		}
		current = current[:0]
		for owner, values := range levelChildren {
			children[owner] = values
			current = append(current, values...)
		}
	}
	return paragraphs, children, nil
}

func (s Store) contentRelatedObjects(ctx context.Context, relationTable, targetTable string, owners []objectVersion, mode string, limitPerOwner int) (map[objectVersion][]contentHierarchyObject, error) {
	refs, err := s.contentRelationRefs(ctx, relationTable, owners, limitPerOwner)
	if err != nil {
		return nil, err
	}
	var targetOIs []int64
	for _, owner := range uniqueObjectVersions(owners) {
		for _, ref := range refs[owner] {
			targetOIs = append(targetOIs, ref.RefOI)
		}
	}
	targets, err := s.contentCurrentObjects(ctx, targetTable, targetOIs, mode)
	if err != nil {
		return nil, err
	}
	result := map[objectVersion][]contentHierarchyObject{}
	for _, owner := range uniqueObjectVersions(owners) {
		for _, ref := range refs[owner] {
			target := targets[ref.RefOI]
			target.Seq = ref.Seq
			result[owner] = append(result[owner], target)
		}
	}
	return result, nil
}

func (s Store) contentRelationRefs(ctx context.Context, table string, owners []objectVersion, limitPerOwner int) (map[objectVersion][]contentRelationRef, error) {
	result := map[objectVersion][]contentRelationRef{}
	scanned := map[objectVersion]int{}
	rows, err := s.readRelationRows(ctx, designmodel.RelationRead{Table: table, Owners: relationOwners(owners), WithVersion: true})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		ownerOI, err := designmodel.RelationLong(row["OWNER_OI"])
		if err != nil {
			return nil, err
		}
		ownerVersion, err := designmodel.RelationLong(row["OWNER_VERSION"])
		if err != nil {
			return nil, err
		}
		seq, err := designmodel.RelationLong(row["SEQ_NUM"])
		if err != nil {
			return nil, err
		}
		refOI, err := designmodel.RelationLong(row["REF_OI"])
		if err != nil {
			return nil, err
		}
		owner := objectVersion{OI: ownerOI, Version: ownerVersion}
		if !contentRelationRowWithinLimit(scanned, owner, limitPerOwner) {
			continue
		}
		if row["REF_OI"].IsNull() || refOI == 0 {
			continue
		}
		result[owner] = append(result[owner], contentRelationRef{Seq: seq, RefOI: refOI})
	}
	return result, nil
}

func contentRelationRowWithinLimit(scanned map[objectVersion]int, owner objectVersion, limit int) bool {
	if limit <= 0 {
		return true
	}
	if scanned[owner] >= limit {
		return false
	}
	scanned[owner]++
	return true
}

func (s Store) contentCurrentObjects(ctx context.Context, table string, ois []int64, mode string) (map[int64]contentHierarchyObject, error) {
	if s.cache.contentObjects == nil {
		s.cache.contentObjects = map[string]contentHierarchyObject{}
	}
	result := map[int64]contentHierarchyObject{}
	var pending []int64
	for _, oi := range uniqueInt64s(ois) {
		if oi == 0 {
			continue
		}
		key := contentObjectCacheKey(table, mode, oi)
		if cached, ok := s.cache.contentObjects[key]; ok {
			result[oi] = cached
			continue
		}
		pending = append(pending, oi)
	}
	for start := 0; start < len(pending); start += s.batchSize() {
		end := min(start+s.batchSize(), len(pending))
		if table == "MESSAGE" {
			if err := s.cacheMessageCurrentObjects(ctx, pending[start:end], mode); err != nil {
				return nil, err
			}
			for _, oi := range pending[start:end] {
				result[oi] = s.cache.contentObjects[contentObjectCacheKey(table, mode, oi)]
			}
			continue
		}
		if table == "SECTION" {
			sections, err := s.sectionTargets(ctx, pending[start:end], []string{"OI", "VERSION", "NAME"}, mode, false)
			if err != nil {
				return nil, err
			}
			for _, section := range sections {
				key := contentObjectCacheKey(table, mode, section.Integer("OI"))
				s.cache.contentObjects[key] = contentHierarchyObject{Name: section.Text("NAME"), OI: section.Integer("OI"), Version: section.Integer("VERSION")}
			}
			for _, oi := range pending[start:end] {
				key := contentObjectCacheKey(table, mode, oi)
				if _, ok := s.cache.contentObjects[key]; !ok {
					s.cache.contentObjects[key] = contentHierarchyObject{}
				}
				result[oi] = s.cache.contentObjects[key]
			}
			continue
		}
		if s.readModel == nil {
			return nil, fmt.Errorf("current header reads require the shared read model")
		}
		headers, _, err := s.readModel.CurrentHeaders(ctx, table, pending[start:end], designmodel.VersionMode(mode))
		if err != nil {
			return nil, err
		}
		for _, header := range headers {
			key := contentObjectCacheKey(table, mode, header.OI)
			s.cache.contentObjects[key] = contentHierarchyObject{Name: header.Name, OI: header.OI, Version: header.Version}
		}
		for _, oi := range pending[start:end] {
			key := contentObjectCacheKey(table, mode, oi)
			if _, ok := s.cache.contentObjects[key]; !ok {
				s.cache.contentObjects[key] = contentHierarchyObject{}
			}
			result[oi] = s.cache.contentObjects[key]
		}
	}
	return result, nil
}

func contentObjectCacheKey(table, mode string, oi int64) string {
	return strings.ToUpper(strings.TrimSpace(table)) + ":" + mode + ":" + strconv.FormatInt(oi, 10)
}

func (s Store) loadContentOwnerRows(ctx context.Context, owners []contentOwnerVersion, componentTypes []int64, result map[contentOwnerVersion][]contentPayloadRow) error {
	rows, _, err := s.readModel.ComponentRows(ctx, "COMPONENT", uniqueContentOwners(owners), componentTypes, false, false)
	if err != nil {
		return err
	}
	for _, row := range rows {
		owner := row.Owner
		result[owner] = append(result[owner], contentPayloadRow{
			OwnerOI: owner.OI, OwnerVersion: owner.Version, OwnerTN: owner.TN,
			LanguageOI: row.LanguageOI, ComponentSeq: row.Seq,
			ComponentType: parseInt(row.ComponentType), OwnerTable: "COMPONENT", Payload: row.Content,
		})
	}
	return nil
}

func (s Store) loadContentLibraryRefs(ctx context.Context, owners []contentOwnerVersion, result map[contentOwnerVersion][]contentLibraryPlacement) error {
	rows, _, err := s.readModel.ComponentRows(ctx, "COMPONENT", uniqueContentOwners(owners), nil, true, false)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if oi := parseInt(row.LibraryOI); oi != 0 {
			result[row.Owner] = append(result[row.Owner], contentLibraryPlacement{OI: oi, LanguageOI: row.LanguageOI, Seq: row.Seq})
		}
	}
	return nil
}

func (s Store) contentLibraryRows(ctx context.Context, ois []int64, mode string) (map[int64]contentLibraryRow, error) {
	objects, err := s.contentCurrentObjects(ctx, "LIBRARYCOMPONENT", ois, mode)
	if err != nil {
		return nil, err
	}
	var owners []contentOwnerVersion
	for _, oi := range uniqueInt64s(ois) {
		object := objects[oi]
		if object.OI != 0 && object.Version != 0 {
			owners = append(owners, contentOwnerVersion{OI: object.OI, Version: object.Version})
		}
	}
	result := map[int64]contentLibraryRow{}
	rows, _, err := s.readModel.ComponentRows(ctx, "LIBRARYCOMPONENT", owners, nil, false, false)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.Owner.OI] = contentLibraryRow{Object: objects[row.Owner.OI], ComponentType: parseInt(row.ComponentType), Payload: row.Content}
	}
	return result, nil
}

func uniqueContentOwners(values []contentOwnerVersion) []contentOwnerVersion {
	seen := map[contentOwnerVersion]bool{}
	result := make([]contentOwnerVersion, 0, len(values))
	for _, value := range values {
		if value.OI == 0 || value.Version == 0 || value.TN == 0 || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

package exstream

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

// prefetchContentTreeDocuments fills the read caches for the per-document
// content-tree walk, one hierarchy level at a time and for every document of
// the application at once.
//
// The walk below is per document because its answer is per document, and each
// document asked the repository for its own header, its own page and section
// placements, its own page and section targets, its own paragraphs, and the
// relation rows of its own components. That is one round trip per family per
// document, so an application of a hundred documents issued well over a thousand
// statements. On a local SQLite file that is cheap; on a production SQL Server
// it is the whole command.
//
// Every read warmed here is the exact read the walk performs, keyed by the same
// identity, so the walk receives the same rows and only the round trips change.
// Document headers are selected by the same name the walk uses, not by the
// application graph's owner/version pair: a Trashcan twin, a duplicate name or a
// numeric name would otherwise answer with a different document than the
// recorded walk did.
//
// A prefetch failure is not a walk failure. Every cache it fills is also filled
// on demand by the per-document read, so a backend that refuses one wide batch
// costs round trips rather than an answer.
// It returns nothing: a refused batch leaves the caches it filled so far and the
// per-document read answers the rest, which is the same answer at a higher cost.
func (s Store) prefetchContentTreeDocuments(ctx context.Context, names []string, mode string) {
	if s.cache == nil || len(names) == 0 {
		return
	}
	_ = s.prefetchDocumentHeaders(ctx, names, mode)
	var ruleOIs []int64
	for _, name := range names {
		if header, ok := s.cachedDocumentHeader(name, mode); ok {
			appendNonZeroOI(&ruleOIs, header.RuleOI)
		}
	}
	_ = s.prefetchLibraryRules(ctx, ruleOIs)
	var pairs []designmodel.ObjectVersion
	for _, name := range names {
		if header, ok := s.cachedDocumentHeader(name, mode); ok && header.OI != 0 && header.Version != 0 {
			pairs = append(pairs, designmodel.ObjectVersion{OI: int32(header.OI), Version: int32(header.Version)})
		}
	}
	if len(pairs) == 0 {
		return
	}
	_ = s.prefetchContentTreePageLevel(ctx, pairs, mode)
	_ = s.prefetchContentTreeSectionLevel(ctx, pairs, mode)
}

// prefetchDocumentHeaders reads the document rows the walk will select again by
// name, and records each answer under the name the walk asks with. The read is
// batched inside the model, so an application with more documents than one batch
// still costs a bounded number of statements.
//
// A name that spells an OI answers with the document that OI names, so the row it
// answers with is recorded under the requested name as well as under the stored
// name; both keys answer the same row.
func (s Store) prefetchDocumentHeaders(ctx context.Context, names []string, mode string) error {
	rows, _, err := s.readModel.DocumentsByName(ctx, names, mode)
	if err != nil {
		return err
	}
	byName := make(map[string]designmodel.DocumentScalars, len(rows))
	byOI := make(map[int64]designmodel.DocumentScalars, len(rows))
	for _, row := range rows {
		// The batch is ordered by name and then newest version first, so the
		// first row of each name is the one the single-name read answers with.
		// An OI is answered by its newest version, whichever read returned it:
		// the name read can return an older version of an OI whose name it was
		// asked for, and that row must not answer the OI.
		if _, held := byName[row.Text("NAME")]; !held {
			byName[row.Text("NAME")] = row
		}
		oi := row.Integer("OI")
		if held, ok := byOI[oi]; !ok || row.Integer("VERSION") > held.Integer("VERSION") {
			byOI[oi] = row
		}
	}
	for _, name := range names {
		// SelectDocument reads a name that spells an OI by that OI and ignores the
		// name column, so a document named "17" never answers a request for OI 17.
		row, ok := byName[name]
		if oi := parseInt(strings.TrimSpace(name)); oi > 0 {
			row, ok = byOI[int64(oi)]
		}
		if !ok {
			continue
		}
		header, err := s.documentVersionFromScalars(ctx, row, mode)
		if err != nil {
			return err
		}
		if s.cache.documentHeaders == nil {
			s.cache.documentHeaders = map[string]DocumentVersion{}
		}
		s.cache.documentHeaders[documentHeaderCacheKey(name, mode)] = header
	}
	return nil
}

// documentVersionFromScalars applies the header checks selectDocument answers
// with, so a batch-read header is refused exactly when the singled read refuses
// it, then enriches it the same way.
func (s Store) documentVersionFromScalars(ctx context.Context, row designmodel.DocumentScalars, mode string) (DocumentVersion, error) {
	for _, column := range []string{"OI", "VERSION", "VERSION_STATUS", "FOLDER_OI", "CHECKOUTSTATUS"} {
		if row.Stored(column).IsNull() {
			if column == "OI" || column == "VERSION" {
				return DocumentVersion{}, fmt.Errorf("document header requires non-NULL %s", column)
			}
			continue
		}
		if _, err := strconv.ParseInt(row.Text(column), 10, 64); err != nil {
			return DocumentVersion{}, fmt.Errorf("document header %s: %w", column, err)
		}
	}
	if row.Stored("NAME").IsNull() {
		return DocumentVersion{}, fmt.Errorf("document header requires non-NULL NAME")
	}
	return s.enrichDocumentVersion(ctx, projectDocumentVersion(row), mode)
}

func documentHeaderCacheKey(name, mode string) string { return mode + ":" + name }

func (s Store) cachedDocumentHeader(name, mode string) (DocumentVersion, bool) {
	if s.cache == nil || s.cache.documentHeaders == nil {
		return DocumentVersion{}, false
	}
	doc, ok := s.cache.documentHeaders[documentHeaderCacheKey(name, mode)]
	return doc, ok
}

// prefetchContentTreePageLevel warms every page read of every document: the
// placement rows, the page targets they name, the frames and rules of those
// pages, and the component references and findings that hang off the pages.
func (s Store) prefetchContentTreePageLevel(ctx context.Context, pairs []designmodel.ObjectVersion, mode string) error {
	if err := s.prefetchDocumentPlacementRows(ctx, "DOCUMENT_X_MESSAGE", pairs, mode); err != nil {
		return err
	}
	var pageOIs []int64
	for _, doc := range pairs {
		for _, page := range s.cachedDocumentPagePlacements(int64(doc.OI), int64(doc.Version)) {
			pageOIs = append(pageOIs, page.RefOI)
		}
	}
	if err := s.prefetchDocumentPageTargets(ctx, pageOIs, mode); err != nil {
		return err
	}
	// Every page a document places belongs to that document's enrichment map, so
	// the batch carries the document with each owner.
	documentOfPage := map[int64]int64{}
	for _, doc := range pairs {
		for _, placement := range s.cachedDocumentPagePlacements(int64(doc.OI), int64(doc.Version)) {
			documentOfPage[placement.RefOI] = int64(doc.OI)
		}
	}
	var frameOwners []objectVersion
	var ruleOIs []int64
	var pageOwners []componentRefOwner
	for _, oi := range uniqueInt64s(pageOIs) {
		target, loaded := s.cachedDocumentPageTarget(oi, mode)
		if !loaded {
			continue
		}
		if target.OI != 0 && target.Version != 0 {
			frameOwners = append(frameOwners, objectVersion{OI: target.OI, Version: target.Version})
			pageOwners = append(pageOwners, componentRefOwner{OI: target.OI, Version: target.Version, TN: "21", Group: documentOfPage[target.OI]})
		}
		appendNonZeroOI(&ruleOIs, target.RuleOI)
	}
	if err := s.prefetchLayoutFrames(ctx, frameOwners); err != nil {
		return err
	}
	// Best effort, exactly as documentPages already treats this enrichment.
	_ = s.prefetchObjectRefs(ctx, "rule", "LIBRARYRULE", ruleOIs)
	if len(pageOwners) == 0 {
		return nil
	}
	perOwner, err := s.componentRefsForOwnerVersions(ctx, pageOwners)
	if err != nil {
		return err
	}
	var refs []ComponentRef
	for _, items := range perOwner {
		refs = append(refs, items...)
	}
	return s.prefetchComponentFindings(ctx, refs, 0)
}

// prefetchContentTreeSectionLevel warms the section walk for every document at
// once, level by level: child sections, their targets, their paragraphs, the
// paragraph targets those name, and the component references and findings of
// the paragraphs.
func (s Store) prefetchContentTreeSectionLevel(ctx context.Context, pairs []designmodel.ObjectVersion, mode string) error {
	if err := s.prefetchDocumentPlacementRows(ctx, "DOCUMENT_X_SECTION", pairs, mode); err != nil {
		return err
	}
	var sectionOIs []int64
	for _, doc := range pairs {
		for _, ref := range s.cachedDocumentSectionPlacements(int64(doc.OI), int64(doc.Version)) {
			sectionOIs = append(sectionOIs, ref.refOI)
		}
	}
	if err := s.prefetchDocumentSectionTargets(ctx, uniqueInt64s(sectionOIs), mode); err != nil {
		return err
	}
	documentOfSection := map[int64]int64{}
	for _, doc := range pairs {
		for _, placement := range s.cachedDocumentSectionPlacements(int64(doc.OI), int64(doc.Version)) {
			documentOfSection[placement.refOI] = int64(doc.OI)
		}
	}
	level := s.sectionTargetVersions(sectionOIs, mode)
	seen := map[string]bool{}
	// A section tree is acyclic, and the walk below keeps its own seen set. The
	// bound is only a guard so a malformed repository cannot make the prefetch run
	// forever.
	for depth := 0; len(level) > 0 && depth < contentTreeSectionDepthBound; depth++ {
		next := make([]objectVersion, 0, len(level))
		for _, owner := range level {
			key := objectVersionKey(owner.OI, owner.Version)
			if seen[key] {
				continue
			}
			seen[key] = true
			next = append(next, owner)
		}
		level = next
		if len(level) == 0 {
			break
		}
		sections := make([]DocumentSection, len(level))
		for i, owner := range level {
			sections[i] = DocumentSection{OI: owner.OI, Version: owner.Version}
		}
		if err := s.prefetchSectionLevel(ctx, sections, mode); err != nil {
			return err
		}
		var paragraphOwners []componentRefOwner
		for _, owner := range level {
			for _, paragraph := range s.cachedSectionParagraphsForPrefetch(owner.OI, owner.Version, mode) {
				if paragraph.Version == 0 || paragraph.RefOI == 0 {
					continue
				}
				paragraphOwners = append(paragraphOwners, componentRefOwner{OI: paragraph.RefOI, Version: paragraph.Version, TN: "21", ParagraphSeq: paragraph.Seq, Group: documentOfSection[owner.OI]})
			}
		}
		if len(paragraphOwners) > 0 {
			perOwner, err := s.componentRefsForOwnerVersions(ctx, paragraphOwners)
			if err != nil {
				return err
			}
			var refs []ComponentRef
			for _, items := range perOwner {
				refs = append(refs, items...)
			}
			if err := s.prefetchComponentFindings(ctx, refs, 0); err != nil {
				return err
			}
		}
		level = s.childSectionVersions(level, mode)
	}
	return nil
}

// contentTreeSectionDepthBound guards the level walk against a repository whose
// section graph loops back on itself.
const contentTreeSectionDepthBound = 256

// sectionTargetVersions resolves the section rows the placement references name.
func (s Store) sectionTargetVersions(ois []int64, mode string) []objectVersion {
	var result []objectVersion
	for _, oi := range uniqueInt64s(ois) {
		target, loaded := s.cachedDocumentSectionTarget(oi, mode)
		if !loaded {
			continue
		}
		if target.OI != 0 && target.Version != 0 {
			result = append(result, objectVersion{OI: target.OI, Version: target.Version})
		}
	}
	return result
}

// childSectionVersions resolves one level's child sections from the child rows
// the level prefetch already cached.
func (s Store) childSectionVersions(level []objectVersion, mode string) []objectVersion {
	var childOIs []int64
	for _, owner := range level {
		refs, _ := s.cachedSectionChildRefs(owner.OI, owner.Version)
		for _, ref := range refs {
			childOIs = append(childOIs, ref.refOI)
		}
	}
	return s.sectionTargetVersions(childOIs, mode)
}

// prefetchDocumentPlacementRows reads the placement rows of both DOCUMENT child
// arrays for every document in one bounded batch each, and caches them under
// the document history they belong to.
func (s Store) prefetchDocumentPlacementRows(ctx context.Context, table string, pairs []designmodel.ObjectVersion, mode string) error {
	var pending []designmodel.ObjectVersion
	for _, pair := range pairs {
		if s.hasCachedDocumentPlacements(table, int64(pair.OI), int64(pair.Version)) {
			continue
		}
		pending = append(pending, pair)
	}
	if len(pending) == 0 {
		return nil
	}
	rows, _, err := s.readModel.DocumentPlacementsForOwners(ctx, table, pending)
	if err != nil {
		return err
	}
	pagePlacements := map[string][]DocumentPage{}
	sectionPlacements := map[string][]sectionChildRef{}
	for _, row := range rows {
		key := objectVersionKey(int64(row.Integer("OWNER_OI")), int64(row.Integer("OWNER_VERSION")))
		if table == "DOCUMENT_X_MESSAGE" {
			pagePlacements[key] = append(pagePlacements[key], DocumentPage{
				Seq:          row.Integer("SEQ_NUM"),
				RefOI:        row.Integer("REF_OI"),
				PagePosition: row.Text("PAGEPOSITION"),
				PageNumber:   row.Text("PAGENUMBER"),
				MaxCopies:    row.Text("MAXCOPIES"),
			})
			continue
		}
		// The per-document read refuses a section placement with a NULL
		// sequence or reference, and this batch keeps that rule.
		if row.Stored("SEQ_NUM").IsNull() || row.Stored("REF_OI").IsNull() {
			return fmt.Errorf("document section placement requires non-NULL sequence/reference")
		}
		sectionPlacements[key] = append(sectionPlacements[key], sectionChildRef{seq: row.Integer("SEQ_NUM"), refOI: row.Integer("REF_OI")})
	}
	if s.cache.documentPagePlacements == nil {
		s.cache.documentPagePlacements = map[string][]DocumentPage{}
	}
	if s.cache.documentSectionPlacements == nil {
		s.cache.documentSectionPlacements = map[string][]sectionChildRef{}
	}
	for _, pair := range pending {
		key := objectVersionKey(int64(pair.OI), int64(pair.Version))
		if table == "DOCUMENT_X_MESSAGE" {
			items := pagePlacements[key]
			if items == nil {
				items = []DocumentPage{}
			}
			s.cache.documentPagePlacements[key] = items
			continue
		}
		items := sectionPlacements[key]
		if items == nil {
			items = []sectionChildRef{}
		}
		s.cache.documentSectionPlacements[key] = items
	}
	return nil
}

func (s Store) hasCachedDocumentPlacements(table string, oi, version int64) bool {
	if s.cache == nil {
		return false
	}
	key := objectVersionKey(oi, version)
	if table == "DOCUMENT_X_MESSAGE" {
		_, ok := s.cache.documentPagePlacements[key]
		return ok
	}
	_, ok := s.cache.documentSectionPlacements[key]
	return ok
}

// documentPagePlacements answers the page placements of one document, from the
// batch cache the level prefetch filled or from a single read otherwise.
func (s Store) documentPagePlacements(ctx context.Context, doc DocumentVersion) ([]DocumentPage, error) {
	if items, ok := s.cacheDocumentPagePlacementHit(doc.OI, doc.Version); ok {
		return items, nil
	}
	rows, _, err := s.readModel.DocumentPlacements(ctx, "DOCUMENT_X_MESSAGE", doc.OI, doc.Version)
	if err != nil {
		return nil, err
	}
	var placements []DocumentPage
	for _, row := range rows {
		placements = append(placements, DocumentPage{Seq: row.Integer("SEQ_NUM"), RefOI: row.Integer("REF_OI"),
			PagePosition: row.Text("PAGEPOSITION"), PageNumber: row.Text("PAGENUMBER"), MaxCopies: row.Text("MAXCOPIES")})
	}
	if s.cache != nil {
		if s.cache.documentPagePlacements == nil {
			s.cache.documentPagePlacements = map[string][]DocumentPage{}
		}
		s.cache.documentPagePlacements[objectVersionKey(doc.OI, doc.Version)] = placements
	}
	return placements, nil
}

// documentSectionPlacements answers the section placements of one document the
// same way, applying the non-NULL sequence/reference checks the single read
// applies.
func (s Store) documentSectionPlacements(ctx context.Context, doc DocumentVersion) ([]sectionChildRef, error) {
	if items, ok := s.cacheDocumentSectionPlacementHit(doc.OI, doc.Version); ok {
		return items, nil
	}
	rows, _, err := s.readModel.DocumentPlacements(ctx, "DOCUMENT_X_SECTION", doc.OI, doc.Version)
	if err != nil {
		return nil, err
	}
	var refs []sectionChildRef
	for _, row := range rows {
		if row.Stored("SEQ_NUM").IsNull() || row.Stored("REF_OI").IsNull() {
			return nil, fmt.Errorf("document section placement requires non-NULL sequence/reference")
		}
		seq, err := designmodel.RelationLong(row.Stored("SEQ_NUM"))
		if err != nil {
			return nil, err
		}
		ref, err := designmodel.RelationLong(row.Stored("REF_OI"))
		if err != nil {
			return nil, err
		}
		refs = append(refs, sectionChildRef{seq: seq, refOI: ref})
	}
	if s.cache != nil {
		if s.cache.documentSectionPlacements == nil {
			s.cache.documentSectionPlacements = map[string][]sectionChildRef{}
		}
		s.cache.documentSectionPlacements[objectVersionKey(doc.OI, doc.Version)] = refs
	}
	return refs, nil
}

func (s Store) cacheDocumentPagePlacementHit(oi, version int64) ([]DocumentPage, bool) {
	if s.cache == nil || s.cache.documentPagePlacements == nil {
		return nil, false
	}
	items, ok := s.cache.documentPagePlacements[objectVersionKey(oi, version)]
	return items, ok
}

func (s Store) cacheDocumentSectionPlacementHit(oi, version int64) ([]sectionChildRef, bool) {
	if s.cache == nil || s.cache.documentSectionPlacements == nil {
		return nil, false
	}
	items, ok := s.cache.documentSectionPlacements[objectVersionKey(oi, version)]
	return items, ok
}

func (s Store) cachedDocumentPagePlacements(oi, version int64) []DocumentPage {
	if s.cache == nil || s.cache.documentPagePlacements == nil {
		return nil
	}
	return s.cache.documentPagePlacements[objectVersionKey(oi, version)]
}

func (s Store) cachedDocumentSectionPlacements(oi, version int64) []sectionChildRef {
	if s.cache == nil || s.cache.documentSectionPlacements == nil {
		return nil
	}
	return s.cache.documentSectionPlacements[objectVersionKey(oi, version)]
}

// cachedSectionParagraphsForPrefetch answers the paragraphs the level prefetch
// just loaded, without the copy cachedSectionParagraphs returns to callers that
// edit what they were handed.
func (s Store) cachedSectionParagraphsForPrefetch(oi, version int64, mode string) []SectionParagraph {
	if s.cache == nil || s.cache.sectionParagraphs == nil {
		return nil
	}
	return s.cache.sectionParagraphs[mode+":"+objectVersionKey(oi, version)]
}

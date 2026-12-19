package exstream

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

// contentOwnerDiscoveryLimit caps the owner inventory the unreached pass reads.
//
// It is the published object-list bound, so a repository larger than an object
// list can enumerate is reported as a capped inventory rather than searched as a
// silent prefix. A source may carry a smaller limit so the cap can be
// exercised on a small repository.
const contentOwnerDiscoveryLimit = designmodel.MaxObjectDiscoveryLimit

// contentSearchOwnerChunk is how many located owners one batch reads.
//
// It is the memory bound of a repository-wide search: a chunk holds the payload
// bytes of its owners, which a decoded chunk then turns into text one byte bound
// at a time, so a repository whose text is far larger than the machine can hold
// still searches in bounded passes. It must not change the answer, only the
// number of round trips.
//
// 64 owners per batch bounds peak resident memory while still reading enough
// payload bytes per round; a larger batch mostly raises the payload bytes held
// between reading and decoding.
const contentSearchOwnerChunk = 64

// contentOwnerWalkVisitor is what a repository-wide walk reports.
//
// Scope is called once per application before its first row, so the caller can
// account each application exactly as a per-application walk would. Reached
// reports a payload row some application draws; Unreached reports a payload row
// of a text owner no application draws. The two arrive in separate passes and
// the reached pass completes first, because whether an owner is reached is
// decided by the reached pass alone.
//
// Source reports a third kind of text: the stored source of a function or a rule,
// which no application path draws and no CONTENT payload holds. A search that
// cannot use a body leaves it nil, and nil means neither code table is read.
type contentOwnerWalkVisitor struct {
	Scope     func(contentPayloadScope) error
	Reached   func(contentPayloadRow, decodedContentTextRow) error
	Unreached func(contentPayloadRow, decodedContentTextRow) error
	Source    func(contentPayloadRow, decodedContentTextRow) error
}

// ContentOwnerInventory counts the text owners the walk covered, so a caller
// can tell a complete repository search from a capped one.
type ContentOwnerInventory struct {
	Paragraphs        int  `json:"paragraphs"`
	Pages             int  `json:"pages"`
	LibraryComponents int  `json:"library_components"`
	Truncated         bool `json:"truncated,omitempty"`
	// Functions and Rules count the code objects of the selected mode whose stored
	// source the search read. They are counted apart from the payload kinds above
	// because a source body is not a CONTENT payload and nothing was decoded to read
	// it. The count says what was searched, which is what lets a reader tell a design
	// with no functions from one whose function source was searched and does not use
	// the term. A search that reads no source leaves both members out rather than
	// writing a zero for a read it never did: a `--variable` search asks which decoded
	// runs reference a variable, and a source column holds no runs, so it reads neither
	// table and answers about neither. Where the read did run the value is a
	// measurement including zero. Both members stay optional in the published schema,
	// because a search document an older build saved holds neither and must keep
	// validating.
	Functions *int `json:"functions,omitempty" jsonschema:"optional" description:"Functions of the selected mode whose stored source the search read, so an empty answer separates a design with no functions from one whose function source was searched and does not use the term. Only a repository-wide search writes it, including a measured zero; a search that read no source, such as --variable, leaves it out."`
	Rules     *int `json:"rules,omitempty" jsonschema:"optional" description:"Rules of the selected mode whose stored source the search read, counted apart from the payload kinds because a rule condition is a column and no CONTENT payload. Only a repository-wide search writes it, including a measured zero; a search that read no source, such as --variable, leaves it out."`
}

// contentSearchGroup is one application's text owners with every hierarchy path
// that reaches them, in the order the per-application walk visited them.
type contentSearchGroup struct {
	scope  contentPayloadScope
	owners []contentLocatedOwner
}

// VisitContentOwnerBatches searches every text owner of the selected mode once.
//
// A per-application walk reads and decodes a shared paragraph or library
// component once per application that draws it: a repeated row would be decoded
// once for every placement. This walk names the owners directly, reads each
// distinct row once, and decodes it once, then replays the application paths in
// the order the per-application walk produced them so the match list and its
// accounting stay comparable.
//
// It also names the owners no application draws, which the per-application walk
// structurally cannot see. Those rows are reported through
// contentOwnerWalkVisitor.Unreached with a location that carries the owner and
// no application.
//
// And it reads the stored source of functions and rules, text that neither walk
// can reach because no application path draws a function and no payload holds a
// rule condition. Those rows arrive last, through
// contentOwnerWalkVisitor.Source, so the match list keeps its order (see
// content_search_source.go).
func (source storeContentPayloadSource) VisitContentOwnerBatches(ctx context.Context, application, mode string,
	cache map[contentPayloadRowKey]decodedContentTextRow, visitor contentOwnerWalkVisitor) (ContentOwnerInventory, error) {

	apps, err := source.contentSearchApplications(ctx, application, mode)
	if err != nil {
		return ContentOwnerInventory{}, err
	}
	groups, err := source.contentSearchGroups(ctx, apps, mode)
	if err != nil {
		return ContentOwnerInventory{}, err
	}
	graph := newContentLibraryGraph()
	rows := newContentOwnerRowCache()
	reached := map[int64]bool{}
	// One chunk spans applications. Most applications draw fewer than a chunk of
	// payload rows, so a chunk per application would spend a round trip on each
	// of them and repeat the shared reads the walk exists to avoid.
	var chunk []contentLocatedOwner
	flush := func() error {
		if len(chunk) == 0 {
			return nil
		}
		located, err := source.contentLocatedOwnerRows(ctx, mode, chunk, graph, rows)
		if err != nil {
			return err
		}
		if err := visitDecodedContentRows(ctx, located, cache, source.contentDecodeChunkBound(), source.decodeChunks, visitor.Reached); err != nil {
			return err
		}
		rows.release(chunk)
		chunk = chunk[:0]
		return nil
	}
	for index := range groups {
		group := groups[index]
		if err := visitor.Scope(group.scope); err != nil {
			return ContentOwnerInventory{}, err
		}
		for _, owner := range group.owners {
			reached[owner.Owner.OI] = true
			chunk = append(chunk, owner)
			if len(chunk) == contentSearchOwnerChunk {
				if err := flush(); err != nil {
					return ContentOwnerInventory{}, err
				}
			}
		}
		// The paths of a walked application are not needed again: every one of
		// them is in the chunk buffer. Releasing them keeps the index of the
		// remaining applications the only one held.
		groups[index].owners = nil
	}
	if err := flush(); err != nil {
		return ContentOwnerInventory{}, err
	}
	// An application-scoped search stops here: "not reached by any application" is a
	// statement about the repository, and the caller asked about one application.
	// The two repository-wide reads stop with it, so a scoped search does not answer
	// with rows it never read.
	if application != "" || visitor.Unreached == nil {
		return ContentOwnerInventory{}, nil
	}
	return source.visitRepositoryWideOwners(ctx, mode, cache, graph, reached, visitor)
}

// visitRepositoryWideOwners reads the text a repository holds beyond the
// application graph: the payloads no application draws, then the stored source of
// functions and rules. That order is the published order of the match list —
// application wording, then wording no application reaches, then stored bodies —
// so the reads cannot be swapped without moving matches in a caller's output.
func (source storeContentPayloadSource) visitRepositoryWideOwners(ctx context.Context, mode string,
	cache map[contentPayloadRowKey]decodedContentTextRow, graph *contentLibraryGraph, reached map[int64]bool,
	visitor contentOwnerWalkVisitor) (ContentOwnerInventory, error) {

	inventory, err := source.visitUnreachedContentOwners(ctx, mode, cache, graph, reached, visitor.Unreached)
	if err != nil {
		return inventory, err
	}
	if err := source.visitContentSourceOwners(ctx, mode, visitor.Source, &inventory); err != nil {
		return inventory, err
	}
	return inventory, nil
}

// contentSearchApplications resolves the applications a search covers, in the
// order the published scope list uses.
func (source storeContentPayloadSource) contentSearchApplications(ctx context.Context, application, mode string) ([]ApplicationVersion, error) {
	if application != "" {
		app, err := source.store.selectApplication(ctx, application, mode)
		if err != nil {
			return nil, err
		}
		return []ApplicationVersion{app}, nil
	}
	return source.store.ListApplications(ctx, mode)
}

// contentSearchGroups builds every application path that reaches a text owner.
//
// The relation reads behind it are the same reads the per-application walk
// issues, asked once for all applications instead of once per application, and
// the path assembly below follows contentApplicationOwners exactly: pages of
// every document first, then the sections of every document in reference order,
// then the messages of every campaign in reference order.
func (source storeContentPayloadSource) contentSearchGroups(ctx context.Context, apps []ApplicationVersion, mode string) ([]contentSearchGroup, error) {
	appOwners := make([]objectVersion, 0, len(apps))
	for _, app := range apps {
		if app.OI != 0 && app.Version != 0 {
			appOwners = append(appOwners, objectVersion{OI: app.OI, Version: app.Version})
		}
	}
	appOwners = uniqueObjectVersions(appOwners)
	campaignMessages, err := source.store.campaignMessageLocations(ctx, appOwners, mode)
	if err != nil {
		return nil, err
	}
	documents, err := source.store.contentRelatedObjects(ctx, "APPL_X_DOCUMENT", "DOCUMENT", appOwners, mode, 0)
	if err != nil {
		return nil, err
	}
	var documentOwners []objectVersion
	for _, owner := range appOwners {
		for _, document := range documents[owner] {
			if document.OI != 0 && document.Version != 0 {
				documentOwners = append(documentOwners, objectVersion{OI: document.OI, Version: document.Version})
			}
		}
	}
	pages, err := source.store.contentRelatedObjects(ctx, "DOCUMENT_X_MESSAGE", "MESSAGE", documentOwners, mode, 0)
	if err != nil {
		return nil, err
	}
	rootSections, err := source.store.contentRelatedObjects(ctx, "DOCUMENT_X_SECTION", "SECTION", documentOwners, mode, 0)
	if err != nil {
		return nil, err
	}
	paragraphs, childSections, err := source.store.contentSectionRelations(ctx, rootSections, mode)
	if err != nil {
		return nil, err
	}
	groups := make([]contentSearchGroup, 0, len(apps))
	for _, app := range apps {
		key := objectVersion{OI: app.OI, Version: app.Version}
		group := contentSearchGroup{scope: contentScope(app, mode)}
		for _, document := range documents[key] {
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
				group.owners = append(group.owners, contentLocatedOwner{
					Owner: contentOwnerVersion{OI: page.OI, Version: page.Version, TN: 21},
					Location: ContentTextLocation{
						Application: group.scope.Application, Document: &documentLocation, Page: &pageLocation, OwnerKind: "page",
					},
				})
			}
			seen := map[objectVersion]bool{}
			for _, section := range rootSections[documentKey] {
				appendContentSectionOwners(group.scope, documentLocation, section, nil, seen, paragraphs, childSections, &group.owners)
			}
		}
		appendCampaignMessageOwners(group.scope.Application, campaignMessages[key], &group.owners)
		groups = append(groups, group)
	}
	return groups, nil
}

// An application's design views add no text owners to this walk. APPL_X_EMPDESIGN.REF_OI
// is registered at CONTAINER_LABEL, so the number a view stores names a container
// design, not a page: the COMPONENT rows this walk would read as the view's design
// belong to the page that happens to share the number. COMPONENT has no
// CONTAINER_LABEL owner rows, and the built packages do not carry those pages.

// contentLibraryGraph is the library-component half of a content walk, read
// once for the whole search instead of once per application.
//
// A library component is named by the components that place it, so the walk has
// to resolve the graph transitively; a component placed by fifty applications is
// the same component fifty times over. Its rows are small and few, so keeping the
// whole graph is bounded, and it makes every placement after the first a memory
// read.
type contentLibraryGraph struct {
	rows       map[int64]contentLibraryRow
	components map[contentOwnerVersion][]contentPayloadRow
	refs       map[contentOwnerVersion][]contentLibraryPlacement
	loaded     map[int64]bool
}

func newContentLibraryGraph() *contentLibraryGraph {
	return &contentLibraryGraph{
		rows:       map[int64]contentLibraryRow{},
		components: map[contentOwnerVersion][]contentPayloadRow{},
		refs:       map[contentOwnerVersion][]contentLibraryPlacement{},
		loaded:     map[int64]bool{},
	}
}

// loadContentLibraryGraph expands the graph over the library OIs a set of owners
// places, level by level, reading only OIs it does not already hold.
func (source storeContentPayloadSource) loadContentLibraryGraph(ctx context.Context, mode string, pending []int64, graph *contentLibraryGraph) error {
	seen := map[int64]bool{}
	for len(pending) > 0 {
		var fresh []int64
		for _, oi := range pending {
			if oi == 0 || seen[oi] || graph.loaded[oi] {
				continue
			}
			seen[oi] = true
			fresh = append(fresh, oi)
		}
		if len(fresh) == 0 {
			return nil
		}
		libraryRows, err := source.store.contentLibraryRows(ctx, fresh, mode)
		if err != nil {
			return err
		}
		libraryOwners := make([]contentOwnerVersion, 0, len(fresh))
		for _, oi := range fresh {
			row, ok := libraryRows[oi]
			if !ok || row.Object.OI == 0 || row.Object.Version == 0 {
				return fmt.Errorf("library_component %q not found for mode %q", "OI "+strconv.FormatInt(oi, 10), mode)
			}
			graph.rows[oi] = row
			libraryOwners = append(libraryOwners, contentOwnerVersion{OI: oi, Version: row.Object.Version, TN: 87})
		}
		if err := source.store.loadContentOwnerRows(ctx, libraryOwners, []int64{5, 14, 37}, graph.components); err != nil {
			return err
		}
		if err := source.store.loadContentLibraryRefs(ctx, libraryOwners, graph.refs); err != nil {
			return err
		}
		for _, owner := range libraryOwners {
			graph.loaded[owner.OI] = true
		}
		pending = contentReferencedLibraryOIs(libraryOwners, graph.refs, graph.loaded)
	}
	return nil
}

// contentOwnerRowCache keeps one text owner's payload rows for the whole search,
// so a paragraph fifty applications draw is read from the repository once.
//
// The payload bytes are released as soon as the chunk that read them is decoded
// (see release). What stays is the row's identity, place in its owner and
// decoded text, which is what a later application path needs to report a match:
// keeping the bytes would multiply the repository's text by the number of
// applications that draw it.
type contentOwnerRowCache map[contentOwnerVersion][]contentPayloadRow

func newContentOwnerRowCache() contentOwnerRowCache { return contentOwnerRowCache{} }

// release drops the payload bytes of the owners in a chunk that is decoded.
//
// A released row is never decoded from its own empty payload: every row that
// passed through a decoded chunk has its decode in the walk's cache, which an
// owner walk never clears, so a later application path that reaches the same
// owner is served from memory and needs no bytes.
func (rows contentOwnerRowCache) release(owners []contentLocatedOwner) {
	for _, owner := range owners {
		stored := rows[owner.Owner]
		for index := range stored {
			stored[index].Payload = nil
		}
	}
}

// contentLocatedOwnerRows reads the payload rows behind a set of located owners,
// in the order the per-application walk visited them.
func (source storeContentPayloadSource) contentLocatedOwnerRows(ctx context.Context, mode string,
	owners []contentLocatedOwner, graph *contentLibraryGraph, rows contentOwnerRowCache) ([]contentPayloadRow, error) {

	if len(owners) == 0 {
		return nil, nil
	}
	direct := make([]contentOwnerVersion, 0, len(owners))
	for _, owner := range owners {
		direct = append(direct, owner.Owner)
	}
	direct = uniqueContentOwners(direct)
	batch := contentApplicationBatch{
		owners:      owners,
		rows:        map[contentOwnerVersion][]contentPayloadRow{},
		libraryRefs: map[contentOwnerVersion][]contentLibraryPlacement{},
		libraryRows: graph.rows,
	}
	var missing []contentOwnerVersion
	for _, owner := range direct {
		if _, cached := rows[owner]; !cached {
			missing = append(missing, owner)
		}
	}
	if len(missing) > 0 {
		if err := source.store.loadContentOwnerRows(ctx, missing, []int64{5, 14, 15, 37}, batch.rows); err != nil {
			return nil, err
		}
		for _, owner := range missing {
			rows[owner] = batch.rows[owner]
		}
	}
	for _, owner := range direct {
		batch.rows[owner] = rows[owner]
	}
	if err := source.store.loadContentLibraryRefs(ctx, direct, batch.libraryRefs); err != nil {
		return nil, err
	}
	if err := source.loadContentLibraryGraph(ctx, mode, contentReferencedLibraryOIs(direct, batch.libraryRefs, nil), graph); err != nil {
		return nil, err
	}
	for owner := range graph.components {
		batch.rows[owner] = graph.components[owner]
		batch.libraryRefs[owner] = graph.refs[owner]
	}
	var located []contentPayloadRow
	if err := batch.visit(func(row contentPayloadRow) error {
		located = append(located, row)
		return nil
	}, nil); err != nil {
		return nil, err
	}
	return located, nil
}

// visitDecodedContentRows decodes and reports every row, one chunk of bound
// payload bytes at a time.
//
// A located owner chunk is a memory bound of the read, not of the decode: 64
// owners can carry tens of megabytes of payload, and one table's payload expands
// into several times its bytes once decoded. Decoding everything one batch read
// before visiting any of it held every one of those decoded trees at once, which
// is what a search spent its resident memory on. Visiting a chunk before
// decoding the next one keeps that text to one chunk, and the rows are visited
// in the order they were decoded, so the answer is unchanged.
func visitDecodedContentRows(ctx context.Context, rows []contentPayloadRow, cache map[contentPayloadRowKey]decodedContentTextRow,
	bound int, chunks *int, visit func(contentPayloadRow, decodedContentTextRow) error) error {

	for start := 0; start < len(rows); {
		end := contentDecodeChunkEndWithin(rows, start, bound)
		chunk := rows[start:end]
		if chunks != nil {
			*chunks++
		}
		decoded, err := decodeContentPayloadRows(ctx, chunk, cache)
		if err != nil {
			return err
		}
		for index, row := range chunk {
			if err := visit(row, decoded[index]); err != nil {
				return err
			}
		}
		start = end
	}
	return nil
}

// visitUnreachedContentOwners reports the text owners no application draws.
//
// The owner inventory is read from the repository itself, not from the walk:
// every MESSAGE object of the selected mode is a page or a paragraph, and every
// LIBRARYCOMPONENT object of the selected mode holds a text component when it
// holds wording. Subtracting what the walk reached leaves exactly the wording a
// per-application search cannot see, which is the silent miss this command
// exists to answer.
func (source storeContentPayloadSource) visitUnreachedContentOwners(ctx context.Context, mode string,
	cache map[contentPayloadRowKey]decodedContentTextRow, graph *contentLibraryGraph, reached map[int64]bool,
	visit func(contentPayloadRow, decodedContentTextRow) error) (ContentOwnerInventory, error) {

	rows := newContentOwnerRowCache()
	inventory, messages, err := source.contentMessageInventory(ctx, mode)
	if err != nil {
		return ContentOwnerInventory{}, err
	}
	libraries, err := source.contentLibraryInventory(ctx, mode, &inventory)
	if err != nil {
		return ContentOwnerInventory{}, err
	}
	locations := contentUnreachedMessageLocations(messages, reached)
	for start := 0; start < len(locations); start += contentSearchOwnerChunk {
		end := min(start+contentSearchOwnerChunk, len(locations))
		located, err := source.contentLocatedOwnerRows(ctx, mode, locations[start:end], graph, rows)
		if err != nil {
			return ContentOwnerInventory{}, err
		}
		if err := visitDecodedContentRows(ctx, located, cache, source.contentDecodeChunkBound(), source.decodeChunks, visit); err != nil {
			return ContentOwnerInventory{}, err
		}
		rows.release(locations[start:end])
	}
	for _, oi := range libraries {
		if graph.loaded[oi] {
			continue
		}
		rows, err := source.contentStandaloneLibraryRows(ctx, mode, oi, graph)
		if err != nil {
			return ContentOwnerInventory{}, err
		}
		if err := visitDecodedContentRows(ctx, rows, cache, source.contentDecodeChunkBound(), source.decodeChunks, visit); err != nil {
			return ContentOwnerInventory{}, err
		}
	}
	return inventory, nil
}

// contentMessageInventory names every page and paragraph of the mode.
//
// One discovery read returns every MESSAGE object at the version the mode
// selects, and the stored page type of exactly that version says which of the
// two it is. The discovery read is capped by the published object-list bound;
// reaching the cap is declared rather than silently searching a prefix.
// ownerDiscoveryLimit resolves the inventory bound for this source.
func (source storeContentPayloadSource) ownerDiscoveryLimit() int {
	if source.discoveryLimit > 0 {
		return source.discoveryLimit
	}
	return contentOwnerDiscoveryLimit
}

func (source storeContentPayloadSource) contentMessageInventory(ctx context.Context, mode string) (ContentOwnerInventory, []contentMessageOwner, error) {
	inventory := ContentOwnerInventory{}
	limit := source.ownerDiscoveryLimit()
	identities, _, err := DiscoverObjects(ctx, source.store.readModel,
		ObjectDiscoverySpec{Kind: "message", Table: "MESSAGE", NameColumn: "NAME", HasVersion: true, HasStatus: true},
		"", mode, limit)
	if err != nil {
		return inventory, nil, err
	}
	pairs := make([]objectVersion, 0, len(identities))
	for _, identity := range identities {
		if identity.Version == nil {
			continue
		}
		pairs = append(pairs, objectVersion{OI: identity.OI, Version: *identity.Version})
	}
	pageTypes, err := source.store.messagePageTypes(ctx, pairs)
	if err != nil {
		return inventory, nil, err
	}
	owners := make([]contentMessageOwner, 0, len(identities))
	for _, identity := range identities {
		if identity.Version == nil {
			continue
		}
		owner := contentMessageOwner{Location: ContentObjectLocation{Name: identity.Name, OI: identity.OI, Version: *identity.Version}}
		if pageTypes[identity.OI] == paragraphMessagePageType {
			owner.OwnerKind = "paragraph"
			inventory.Paragraphs++
		} else {
			owner.OwnerKind = "page"
			inventory.Pages++
		}
		owners = append(owners, owner)
	}
	inventory.Truncated = len(identities) >= limit
	return inventory, owners, nil
}

// contentLibraryInventory names every library component of the mode.
func (source storeContentPayloadSource) contentLibraryInventory(ctx context.Context, mode string, inventory *ContentOwnerInventory) ([]int64, error) {
	limit := source.ownerDiscoveryLimit()
	identities, _, err := DiscoverObjects(ctx, source.store.readModel,
		ObjectDiscoverySpec{Kind: designmodel.KindLibraryComponent, Table: "LIBRARYCOMPONENT", NameColumn: "NAME", HasVersion: true, HasStatus: true},
		"", mode, limit)
	if err != nil {
		return nil, err
	}
	ois := make([]int64, 0, len(identities))
	for _, identity := range identities {
		if identity.OI != 0 {
			ois = append(ois, identity.OI)
		}
	}
	inventory.LibraryComponents = len(ois)
	inventory.Truncated = inventory.Truncated || len(identities) >= limit
	return ois, nil
}

// contentMessageOwner is one page or paragraph of the mode without a reachable
// application path.
type contentMessageOwner struct {
	Location  ContentObjectLocation
	OwnerKind string
}

// contentUnreachedMessageLocations keeps the pages and paragraphs no application
// reaches, in inventory order.
func contentUnreachedMessageLocations(owners []contentMessageOwner, reached map[int64]bool) []contentLocatedOwner {
	locations := make([]contentLocatedOwner, 0, len(owners))
	for _, owner := range owners {
		if reached[owner.Location.OI] {
			continue
		}
		location := ContentTextLocation{OwnerKind: owner.OwnerKind}
		paragraph := owner.Location
		if owner.OwnerKind == "paragraph" {
			location.Paragraph = &paragraph
		} else {
			location.Page = &paragraph
		}
		locations = append(locations, contentLocatedOwner{
			Owner:    contentOwnerVersion{OI: owner.Location.OI, Version: owner.Location.Version, TN: 21},
			Location: location,
		})
	}
	return locations
}

// contentStandaloneLibraryRows reads a library component no application places,
// with the structure it draws. The library's own CONTENT comes first because
// that is where the per-application walk puts it: its wording is in that payload
// when it is a table or a text component, and its COMPONENT rows hold the
// children it draws.
func (source storeContentPayloadSource) contentStandaloneLibraryRows(ctx context.Context, mode string, oi int64, graph *contentLibraryGraph) ([]contentPayloadRow, error) {
	if err := source.loadContentLibraryGraph(ctx, mode, []int64{oi}, graph); err != nil {
		return nil, err
	}
	stored, ok := graph.rows[oi]
	if !ok {
		return nil, nil
	}
	location := ContentTextLocation{OwnerKind: "library_component", Libraries: []ContentObjectLocation{
		{Name: stored.Object.Name, OI: stored.Object.OI, Version: stored.Object.Version},
	}}
	owner := contentOwnerVersion{OI: oi, Version: stored.Object.Version, TN: 87}
	located := []contentLocatedOwner{{Owner: owner, Location: location}}
	var rows []contentPayloadRow
	if len(stored.Payload) > 0 {
		rows = append(rows, contentPayloadRow{
			Location: location, OwnerOI: oi, OwnerVersion: stored.Object.Version,
			ComponentType: stored.ComponentType, OwnerTable: "LIBRARYCOMPONENT", OwnerTN: 87,
			DirectLibrary: true, Payload: stored.Payload,
		})
	}
	batch := contentApplicationBatch{
		owners:      located,
		rows:        map[contentOwnerVersion][]contentPayloadRow{owner: graph.components[owner]},
		libraryRefs: map[contentOwnerVersion][]contentLibraryPlacement{owner: graph.refs[owner]},
		libraryRows: graph.rows,
	}
	if err := batch.visit(func(row contentPayloadRow) error {
		rows = append(rows, row)
		return nil
	}, nil); err != nil {
		return nil, err
	}
	return rows, nil
}

// messagePageTypes reads the stored page type of exact selected versions.
//
// It is one bounded transposition of the MESSAGE rows the mode selected, in
// batches of the adapter stride, so the class of every owner is a stored fact of
// the version being searched rather than a guess from a traversal route.
func (s Store) messagePageTypes(ctx context.Context, pairs []objectVersion) (map[int64]int64, error) {
	result := map[int64]int64{}
	if s.readModel == nil {
		return result, fmt.Errorf("message page types require the shared read model")
	}
	for start := 0; start < len(pairs); start += s.batchSize() {
		end := min(start+s.batchSize(), len(pairs))
		batch := make([]designmodel.ObjectVersion, 0, end-start)
		for _, pair := range pairs[start:end] {
			batch = append(batch, designmodel.ObjectVersion{OI: int32(pair.OI), Version: int32(pair.Version)})
		}
		rows, _, err := s.readModel.MessageExactRows(ctx, []string{"OI", "MSGPAGETYPE"}, batch)
		if err != nil {
			return result, err
		}
		for _, row := range rows {
			storedOI, err := strconv.ParseInt(strings.TrimSpace(row.Text("OI")), 10, 64)
			if err != nil {
				continue
			}
			pageType, err := strconv.ParseInt(strings.TrimSpace(row.Text("MSGPAGETYPE")), 10, 64)
			if err != nil {
				continue
			}
			result[storedOI] = pageType
		}
	}
	return result, nil
}

// paragraphMessagePageType is the stored page type every paragraph carries. The
// page identity in the design-owned kind registry selects on the same column and
// value, so a page is every other stored type.
const paragraphMessagePageType = 8

package exstream

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

const applicationSnapshotContentDepth = 3

// ApplicationSnapshot is the deterministic application model shared by
// reports and diffs. It contains only stable repository facts and validated
// decoded text; unknown payload slices are represented by AccountingIssues.
type ApplicationSnapshot struct {
	Application ApplicationProperties     `json:"application"`
	Mode        string                    `json:"mode"`
	Properties  []SnapshotProperty        `json:"properties,omitempty"`
	Nodes       []ApplicationSnapshotNode `json:"nodes"`
	TextItems   []ContentTextItem         `json:"text_items"`
	// ComposedText is one entry per owner whose stored form is a composition:
	// its composed stream, or the reason this build could not establish it. See
	// content_composed.go.
	ComposedText     []ApplicationSnapshotComposedText `json:"composed_text,omitempty"`
	Inventories      ApplicationSnapshotInventories    `json:"inventories"`
	Accounting       ContentPayloadAccounting          `json:"accounting"`
	AccountingIssues []ContentDecodeIssue              `json:"accounting_issues,omitempty"`
	// LifecycleFindings carries the approval inconsistencies the closure met -
	// a reference the approved design makes to an object with no approved
	// version - through to everything built on a snapshot. Exstream fails a
	// package build on exactly that, so a snapshot that dropped it would let
	// app state and app report describe an application that cannot be built
	// without saying so.
	LifecycleFindings []string `json:"lifecycle_findings,omitempty"`
}

type SnapshotProperty struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type SnapshotPathElement struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	OI      int64  `json:"oi,omitempty"`
	Version int64  `json:"version,omitempty"`
	Seq     int64  `json:"seq,omitempty"`
}

type ApplicationSnapshotNode struct {
	Order      int64                    `json:"order"`
	Kind       string                   `json:"kind"`
	Name       string                   `json:"name"`
	OI         int64                    `json:"oi,omitempty"`
	Version    int64                    `json:"version,omitempty"`
	Seq        int64                    `json:"seq,omitempty"`
	Path       []SnapshotPathElement    `json:"path"`
	Properties []SnapshotProperty       `json:"properties,omitempty"`
	Accounting ContentPayloadAccounting `json:"accounting"`
}

type SnapshotInventoryItem struct {
	Kind    string `json:"kind"`
	Name    string `json:"name,omitempty"`
	OI      int64  `json:"oi"`
	Version int64  `json:"version,omitempty"`
	Status  string `json:"status,omitempty"`
	// ApprovedVersionMissing marks an entry an approved read could only fill
	// from a version that is not approved. It travels with the item because
	// the version does: a document that published the fallback version without
	// the mark would state the approved design contains something it does not.
	ApprovedVersionMissing bool `json:"approved_version_missing,omitempty"`
	// Calculation is a variable's stored calculation settings. It is a pointer
	// because unread and unset are different facts: nil means this snapshot
	// never read the variable's row, and a present group with an empty member
	// means the row was read and stored no value the format's enumeration
	// names. A consumer that collapsed the two would report agreement about a
	// setting nobody looked at.
	//
	// Only the application's own variable list carries these columns, so a
	// variable reached by reference alone has nil here. Filling it costs no
	// query: applicationVariables already selects VALCALCMETHOD, COMPUTETIME,
	// and COMPTIME_POSTSORT for that list.
	Calculation *SnapshotVariableCalculation `json:"calculation,omitempty"`
}

// SnapshotVariableCalculation is how and when a variable gets its value,
// resolved to the stored labels.
//
// Labels only, never the stored ordinals. The repository and a compiled package
// write the same enumeration at different ordinals wherever a value set has been
// compacted, so the ordinal is the one member guaranteed to disagree across the
// two sources this snapshot is projected into. The label tables live once, in
// internal/payload.
type SnapshotVariableCalculation struct {
	Method      string `json:"method,omitempty"`
	ComputeTime string `json:"compute_time,omitempty"`
	PostSort    string `json:"post_sort,omitempty"`
}

type ApplicationSnapshotInventories struct {
	Variables []SnapshotInventoryItem `json:"variables"`
	Rules     []SnapshotInventoryItem `json:"rules"`
	// Functions are the EFUNCTION rows this closure reaches. They are their own
	// inventory rather than resources because a function is code the design
	// calls, like a rule, and because a compiled package publishes them as their
	// own object class, so a function without an inventory entry has no object to
	// pair with and its body is never compared.
	Functions []SnapshotInventoryItem `json:"functions"`
	Resources []SnapshotInventoryItem `json:"resources"`
}

type ContentDecodeIssue struct {
	Location        ContentTextLocation          `json:"location"`
	OwnerTable      string                       `json:"owner_table"`
	OwnerOI         int64                        `json:"owner_oi"`
	OwnerVersion    int64                        `json:"owner_version"`
	OwnerTN         int64                        `json:"owner_tn"`
	LanguageOI      int64                        `json:"language_oi"`
	ComponentSeq    int64                        `json:"component_seq"`
	ComponentType   int64                        `json:"component_type"`
	CellKind        string                       `json:"cell_kind,omitempty"`
	Status          string                       `json:"status"`
	RejectionReason ContentDecodeRejectionReason `json:"rejection_reason"`
	Reason          string                       `json:"reason"`
}

func (s Store) ApplicationSnapshot(ctx context.Context, application, mode string) (ApplicationSnapshot, error) {
	s = s.WithMode(mode)
	treeStore := s
	treeStore.cache = &storeCache{}
	tree, err := treeStore.ApplicationContentTree(ctx, application, mode, applicationSnapshotContentDepth)
	if err != nil {
		return ApplicationSnapshot{}, err
	}
	// Decode each bounded batch as it arrives instead of retaining every payload.
	source := storeContentPayloadSource{store: s}
	return buildApplicationSnapshotWithDecodedRows(ctx, tree, source, NewContentPayloadDecoder(), s.decodeCache.decodedRows())
}

// ResolveApplicationMode returns the mode this store must read for a caller's
// version selection. "latest" and "approved" come back unchanged, so a command
// that names no history reads and answers exactly as it did before.
//
// A mode that names one application history is resolved the way
// 'app diff --left-version' resolves one, through the history list 'app versions'
// prints: the stored VERSION and the display version printed beside it both name
// one history, and the mode handed to the readers always carries the stored
// VERSION. A number that names no history is refused with the histories the
// application does hold, which is the refusal a caller of 'app versions' can act
// on rather than an application reported as missing.
func (s Store) ResolveApplicationMode(ctx context.Context, application, mode string) (string, error) {
	// The history list this resolution reads is mode-free, but every exported
	// read that takes a mode sets it, so a mode never reaches a reference
	// resolver by accident.
	s = s.WithMode(mode)
	version, ok := designmodel.ApplicationHistoryVersion(mode)
	if !ok {
		return mode, nil
	}
	resolved, err := s.resolveApplicationVersion(ctx, application, version)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("version:%d", resolved), nil
}

func (s Store) ApplicationSnapshotVersion(ctx context.Context, application string, version int64) (ApplicationSnapshot, error) {
	if version <= 0 {
		return ApplicationSnapshot{}, fmt.Errorf("application version must be greater than zero")
	}
	mode, err := s.ResolveApplicationMode(ctx, application, fmt.Sprintf("version:%d", version))
	if err != nil {
		return ApplicationSnapshot{}, err
	}
	return s.ApplicationSnapshot(ctx, application, mode)
}

// resolveApplicationVersion maps the number a caller passed onto the stored
// VERSION of one listed history.
//
// 'app versions' shows two numbers for the same row: the stored VERSION that
// --json prints, and the display version beside it. A reader copies whichever
// number is in front of them, so both name a history here, and a stored VERSION
// wins when one number names both, which keeps one number meaning one history.
// A number that names no history is refused with the histories the application
// does hold, because the snapshot's own refusal - "application not found" -
// reads as an unknown application rather than an unknown version.
//
// The history is read for the identity the argument names, which is the stored
// NAME and, when no row carries that NAME, the application OI. A reader who
// copied an OI out of 'app list' or an error message therefore gets the same
// two readings of one history that 'app versions' prints.
//
// A store built without the shared read model, and an argument that names no
// identity at all, have no history list to compare against and pass the version
// through unchanged; the snapshot then selects or refuses it alone.
func (s Store) resolveApplicationVersion(ctx context.Context, application string, version int64) (int64, error) {
	histories, _, err := applicationVersionHistory(ctx, s.readModel, application)
	if err != nil {
		return 0, err
	}
	if len(histories) == 0 {
		return version, nil
	}
	listed := make([]int64, 0, len(histories))
	seen := make(map[int64]bool, len(histories))
	for _, history := range histories {
		stored := int64(history.Version)
		if !seen[stored] {
			seen[stored] = true
			listed = append(listed, stored)
		}
	}
	if seen[version] {
		return version, nil
	}
	// A history with a nonzero minor reads as "1.02", which no integer argument
	// can name, so the display form is only a second reading for whole numbers.
	// Several histories can share a display version; the greatest stored VERSION
	// wins, which is the order the snapshot's own selection reads them in.
	resolved := int64(0)
	for _, stored := range listed {
		display, parseErr := strconv.ParseInt(displayVersion(stored), 10, 64)
		if parseErr == nil && display == version && stored > resolved {
			resolved = stored
		}
	}
	if resolved > 0 {
		return resolved, nil
	}
	sort.Slice(listed, func(i, j int) bool { return listed[i] < listed[j] })
	labels := make([]string, len(listed))
	for i, stored := range listed {
		if display := displayVersion(stored); display != "" && display != strconv.FormatInt(stored, 10) {
			labels[i] = fmt.Sprintf("%d (%s)", stored, display)
			continue
		}
		labels[i] = strconv.FormatInt(stored, 10)
	}
	return 0, notFoundf("application %q has no version %d; its versions are %s", application, version, strings.Join(labels, ", "))
}

// ContentDecodeCache holds the CONTENT rows one store has decoded, keyed by the
// row identity the content walk uses.
//
// A snapshot decodes every payload row its closure reaches, and two snapshots of
// one store - the two sides of an 'app diff' between two version modes of one
// profile - reach the same row versions: an object's CONTENT column is one value
// per version, so a second decode of a row both sides hold says nothing new.
// Sharing one bounded cache between those snapshots can reuse decoded rows on
// the second side. A cache belongs to one store, because two repositories reuse
// an object id for different payloads; a store without one decodes per snapshot.
type ContentDecodeCache struct {
	rows map[contentPayloadRowKey]decodedContentTextRow
}

// NewContentDecodeCache returns a cache for one store's CONTENT rows.
func NewContentDecodeCache() *ContentDecodeCache {
	return &ContentDecodeCache{rows: map[contentPayloadRowKey]decodedContentTextRow{}}
}

// decodedRows is the map the content walk reads and fills. It answers for a nil
// cache too, which is how a store that shares nothing decodes a snapshot alone.
func (cache *ContentDecodeCache) decodedRows() map[contentPayloadRowKey]decodedContentTextRow {
	if cache == nil {
		return map[contentPayloadRowKey]decodedContentTextRow{}
	}
	if cache.rows == nil {
		cache.rows = map[contentPayloadRowKey]decodedContentTextRow{}
	}
	return cache.rows
}

func buildApplicationSnapshotWithDecodedRows(ctx context.Context, tree ApplicationContentTree, source contentPayloadSource, decoder ContentPayloadDecoder, decodedRows map[contentPayloadRowKey]decodedContentTextRow) (ApplicationSnapshot, error) {
	snapshot := ApplicationSnapshot{
		Application: tree.Application,
		Mode:        tree.Mode,
		Properties: snapshotProperties(
			"description", tree.Application.Description,
			"locale", tree.Application.LocaleName,
			"document_source", tree.Application.DocumentSourceLabel,
			"max_pages", tree.Application.MaxPages,
			"max_added_pages", tree.Application.MaxAddedPages,
		),
	}
	snapshot.Nodes = snapshotTreeNodes(tree)
	snapshot.Inventories = snapshotInventories(tree)
	snapshot.LifecycleFindings = tree.LifecycleFindings
	applicationName := tree.Application.Name
	tree = ApplicationContentTree{}

	scopes, err := source.ContentScopes(ctx, applicationName, snapshot.Mode)
	if err != nil {
		return snapshot, err
	}
	if len(scopes) != 1 {
		return snapshot, fmt.Errorf("application %q resolved to %d content scopes", applicationName, len(scopes))
	}

	globalSeen := map[contentPayloadRowKey]bool{}
	if decodedRows == nil {
		decodedRows = map[contentPayloadRowKey]decodedContentTextRow{}
	}
	nodeSeen := map[string]map[contentPayloadRowKey]bool{}
	nodeAccounting := map[string]ContentPayloadAccounting{}
	variableNames := map[int64]string{}
	var order int64
	var pendingText []pendingContentText
	composed := newContentComposedBuilder()
	err = visitDecodedContentPayloads(ctx, source, scopes[0], decoder, decodedRows, func(row contentPayloadRow, decoded decodedContentTextRow) error {
		row.Payload = nil
		rowOrders := make([]int64, 0, len(decoded.fragments))
		for range decoded.fragments {
			order++
			rowOrders = append(rowOrders, order)
		}
		composed.add(row, decoded, rowOrders)
		rowKey := row.key()
		if !globalSeen[rowKey] {
			addContentAccounting(&snapshot.Accounting, decoded.status)
			globalSeen[rowKey] = true
			if !contentRowDecoded(decoded.status) {
				snapshot.AccountingIssues = append(snapshot.AccountingIssues, contentDecodeIssue(row, decoded))
			}
		}
		ownerKey := snapshotContentOwnerKey(row.Location)
		if nodeSeen[ownerKey] == nil {
			nodeSeen[ownerKey] = map[contentPayloadRowKey]bool{}
		}
		if !nodeSeen[ownerKey][rowKey] {
			accounting := nodeAccounting[ownerKey]
			addContentAccounting(&accounting, decoded.status)
			nodeAccounting[ownerKey] = accounting
			nodeSeen[ownerKey][rowKey] = true
		}
		for position, fragment := range decoded.fragments {
			pendingText = append(pendingText, pendingContentText{order: rowOrders[position], row: row, status: decoded.status, fragment: fragment})
		}
		return nil
	}, func(location ContentTextLocation) error {
		composed.cycle(location)
		return nil
	})
	if err != nil {
		return snapshot, err
	}
	// The runs are named after the walk rather than inside it, so that every
	// variable an application's wording points at is read in bounded batches
	// instead of one query per run. resolveContentRunNames keeps the order the
	// walk assigned, so the text items are the same in the same sequence.
	if err := prefetchContentRunVariables(ctx, source, pendingText); err != nil {
		return snapshot, err
	}
	for index := range pendingText {
		if err := resolveContentRunNames(ctx, source, snapshot.Mode, pendingText[index].fragment.Runs, variableNames); err != nil {
			return snapshot, err
		}
		snapshot.TextItems = append(snapshot.TextItems,
			contentTextItem(pendingText[index].order, pendingText[index].row, pendingText[index].status, pendingText[index].fragment))
	}
	snapshot.ComposedText = composed.composedTextItems()
	// The composed stream names text_items entries rather than carrying the
	// wording again, so the owners' own items are the whole of what the snapshot
	// draws and one font read covers both.
	if err := resolveSnapshotRunFonts(ctx, source, snapshot.TextItems); err != nil {
		return snapshot, err
	}
	for index := range snapshot.Nodes {
		snapshot.Nodes[index].Accounting = nodeAccounting[snapshotNodeOwnerKey(snapshot.Nodes[index])]
	}
	return snapshot, nil
}

// resolveSnapshotRunFonts attaches the FONT row behind every run that names one,
// in one read for the whole snapshot.
//
// It runs once at the end rather than per fragment because an application draws
// its wording in a handful of fonts, and resolving them per text item would repeat
// the same rows for every paragraph in the design.
//
// Without it the snapshot carries the font OI and nothing else, so a design state
// would declare family, size, style and weight unread on every object with wording,
// and a diff could not compare a font it had the row for.
func resolveSnapshotRunFonts(ctx context.Context, source contentPayloadSource, items []ContentTextItem) error {
	fontSource, ok := source.(contentFontSource)
	if !ok {
		return nil
	}
	wanted := map[int64]struct{}{}
	for index := range items {
		for _, run := range items[index].Fragment.Runs {
			if run.FontOI > 0 {
				wanted[run.FontOI] = struct{}{}
			}
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	ois := make([]int64, 0, len(wanted))
	for oi := range wanted {
		ois = append(ois, oi)
	}
	fonts, err := fontSource.ResolveContentFonts(ctx, ois)
	if err != nil {
		return err
	}
	for index := range items {
		runs := items[index].Fragment.Runs
		for runIndex := range runs {
			if runs[runIndex].FontOI > 0 {
				runs[runIndex].Font = fonts[runs[runIndex].FontOI]
			}
		}
	}
	return nil
}

func contentDecodeIssue(row contentPayloadRow, decoded decodedContentTextRow) ContentDecodeIssue {
	reason := "no validated text slice is available"
	if decoded.status == "partial" {
		reason = "one or more payload text slices remain unknown"
	}
	return ContentDecodeIssue{
		Location: row.Location, OwnerTable: row.OwnerTable, OwnerOI: row.OwnerOI,
		OwnerVersion: row.OwnerVersion, OwnerTN: row.OwnerTN, LanguageOI: row.LanguageOI,
		ComponentSeq: row.ComponentSeq, ComponentType: row.ComponentType, Status: decoded.status,
		CellKind: decoded.cellKind, RejectionReason: decoded.rejectionReason, Reason: reason,
	}
}

func snapshotTreeNodes(tree ApplicationContentTree) []ApplicationSnapshotNode {
	var nodes []ApplicationSnapshotNode
	var order int64
	add := func(kind, name string, oi, version, seq int64, path []SnapshotPathElement, properties []SnapshotProperty) []SnapshotPathElement {
		order++
		element := SnapshotPathElement{Kind: kind, Name: name, OI: oi, Version: version, Seq: seq}
		childPath := append(append([]SnapshotPathElement(nil), path...), element)
		nodes = append(nodes, ApplicationSnapshotNode{Order: order, Kind: kind, Name: name, OI: oi, Version: version, Seq: seq, Path: childPath, Properties: properties})
		return childPath
	}
	applicationPath := add("application", tree.Application.Name, tree.Application.OI, tree.Application.Version, 0, nil, snapshotProperties(
		"status", tree.Application.StatusLabel,
		"description", tree.Application.Description,
		"locale", tree.Application.LocaleName,
		"document_source", tree.Application.DocumentSourceLabel,
		"max_pages", tree.Application.MaxPages,
		"max_added_pages", tree.Application.MaxAddedPages,
	))
	var addComponents func([]ContentComponent, []SnapshotPathElement)
	addComponents = func(components []ContentComponent, parent []SnapshotPathElement) {
		components = append([]ContentComponent(nil), components...)
		sort.SliceStable(components, func(i, j int) bool {
			return snapshotLess(components[i].Seq, parseInt(components[i].LibraryCompOI), components[i].Version, components[i].LanguageOI, components[j].Seq, parseInt(components[j].LibraryCompOI), components[j].Version, components[j].LanguageOI)
		})
		for _, component := range components {
			name := component.ComponentTypeLabel
			if component.LibraryCompName != "" {
				name = component.LibraryCompName
			}
			path := add("component", name, parseInt(component.LibraryCompOI), component.Version, component.Seq, parent, snapshotProperties(
				"component_type", component.ComponentType,
				"component_kind", component.ComponentKind,
				"rule_oi", component.RuleOI,
				"library_component_oi", component.LibraryCompOI,
			))
			addComponents(component.Children, path)
		}
	}
	var addSections func([]ContentTreeSection, []SnapshotPathElement)
	addSections = func(sections []ContentTreeSection, parent []SnapshotPathElement) {
		sections = append([]ContentTreeSection(nil), sections...)
		sort.SliceStable(sections, func(i, j int) bool {
			return snapshotLess(sections[i].Section.Seq, sections[i].Section.OI, sections[i].Section.Version, sections[i].Section.Name, sections[j].Section.Seq, sections[j].Section.OI, sections[j].Section.Version, sections[j].Section.Name)
		})
		for _, section := range sections {
			item := section.Section
			path := add("section", item.Name, item.OI, item.Version, item.Seq, parent, snapshotProperties("status", item.StatusLabel, "flow_target_type", item.FlowTargetType, "named_flow", item.NamedFlowName))
			paragraphs := append([]ContentTreeParagraph(nil), section.Paragraphs...)
			sort.SliceStable(paragraphs, func(i, j int) bool {
				return snapshotLess(paragraphs[i].Paragraph.Seq, paragraphs[i].Paragraph.OI, paragraphs[i].Paragraph.Version, paragraphs[i].Paragraph.Name, paragraphs[j].Paragraph.Seq, paragraphs[j].Paragraph.OI, paragraphs[j].Paragraph.Version, paragraphs[j].Paragraph.Name)
			})
			for _, paragraph := range paragraphs {
				value := paragraph.Paragraph
				paragraphPath := add("paragraph", value.Name, value.OI, value.Version, value.Seq, path, snapshotProperties("status", value.StatusLabel, "type", value.Type, "message_type", value.MessageTypeName))
				addComponents(paragraph.Components, paragraphPath)
			}
			addSections(section.Sections, path)
		}
	}
	for _, document := range tree.Documents {
		value := document.Document
		documentPath := add("document", value.Name, value.OI, value.Version, 0, applicationPath, snapshotProperties("status", value.StatusLabel, "description", value.Description, "rule_oi", value.RuleOI))
		pages := append([]DocumentPage(nil), document.Pages...)
		sort.SliceStable(pages, func(i, j int) bool {
			return snapshotLess(pages[i].Seq, pages[i].OI, pages[i].Version, pages[i].Name, pages[j].Seq, pages[j].OI, pages[j].Version, pages[j].Name)
		})
		for _, page := range pages {
			pagePath := add("page", page.Name, page.OI, page.Version, page.Seq, documentPath, snapshotProperties("status", page.StatusLabel, "page_position", page.PagePositionLabel, "orientation", page.PageOrientation, "size_x", page.SizeX, "size_y", page.SizeY))
			addComponents(page.Components, pagePath)
		}
		addSections(document.Sections, documentPath)
	}
	// A design view is a reference to a container design, not a child surface of
	// the application: CONTAINER_LABEL owns no components, and the package carries
	// its Container Design objects in the same inventory the snapshot already pairs.
	// So the views themselves add no nodes, and the designs they name enter through
	// the resources below.
	return nodes
}

func snapshotLess(leftSeq, leftOI, leftVersion int64, leftTie string, rightSeq, rightOI, rightVersion int64, rightTie string) bool {
	if leftSeq != rightSeq {
		return leftSeq < rightSeq
	}
	if leftOI != rightOI {
		return leftOI < rightOI
	}
	if leftVersion != rightVersion {
		return leftVersion < rightVersion
	}
	return leftTie < rightTie
}

func snapshotProperties(values ...string) []SnapshotProperty {
	properties := make([]SnapshotProperty, 0, len(values)/2)
	for index := 0; index+1 < len(values); index += 2 {
		if values[index+1] != "" {
			properties = append(properties, SnapshotProperty{Name: values[index], Value: values[index+1]})
		}
	}
	return properties
}

func snapshotInventories(tree ApplicationContentTree) ApplicationSnapshotInventories {
	variables := append([]ObjectRef(nil), tree.ReferencedVariables...)
	for _, variable := range tree.Variables {
		variables = append(variables, ObjectRef{OI: variable.OI, Version: variable.Version, Name: variable.Name, StatusLabel: variable.StatusLabel})
	}
	resources := make([]SnapshotInventoryItem, 0)
	appendResources := func(kind string, refs []ObjectRef) {
		for _, ref := range refs {
			resources = append(resources, snapshotInventoryItem(kind, ref))
		}
	}
	appendResources("library_component", tree.ReferencedLibraries)
	appendResources("message", tree.ReferencedMessages)
	appendResources("data_file", graphObjectsToObjectRefs("data_file", tree.DataFiles))
	appendResources("data_file", tree.ReferencedDataFiles)
	appendResources("output_device", tree.ReferencedOutputDevices)
	// The snapshot enumerates APPL_X_CAMPAIGN -> CAMPAIGN, OUTDEV_X_BINCONT ->
	// BIN_CONTENTS and queue inserters, keeping the closure's selected versions,
	// not global rows.
	appendResources("campaign", graphObjectsToObjectRefs("campaign", tree.Campaigns))
	appendResources("bin_contents", tree.ReferencedBinContents)
	appendResources("inserter", tree.ReferencedInserters)
	appendResources("field", tree.ReferencedFields)
	appendResources("barcode", tree.ReferencedBarcodes)
	appendResources("search_key", tree.ReferencedSearchKeys)
	appendResources("font", tree.ReferencedFonts)
	appendResources("named_color", tree.ReferencedNamedColors)
	appendResources("language", tree.ReferencedLanguages)
	// The support catalogs a package publishes as their own object classes.
	//
	// A package's queues, styles, style sheets, locales, message types, font faces,
	// paper types, container designs and cascading styles pair with these sets. Each
	// word here is the one designstate.ObjectTypeFromLabel gives the package's own
	// class label.
	appendResources("queue", graphObjectsToObjectRefs("queue", tree.OutputQueues))
	// A queue's banner pages and the metadata declarations of the owners this
	// closure asks OBJECT_X_METADATA about are the last two classes the content
	// tree already listed and the state dropped. Both are their own class in a
	// package: the report-label table gives type 3 BANNER_PAGE the label "Banner"
	// and type 260 METADATA the label "Metadata", so the words below are the ones
	// designstate.ObjectTypeFromLabel makes from those labels, which is what lets
	// the two sources pair.
	appendResources("banner", tree.ReferencedBannerPages)
	appendResources("metadata", tree.ReferencedMetadata)
	appendResources("style", tree.ReferencedStyles)
	// An application names its own paper types and style sheets in
	// APPL_X_PAPERTYPE and APPL_X_STYLESHEET, exactly as it names the data files
	// and campaigns above, and the content tree already reads both. Both sets must
	// therefore be state objects: an object no page names is not absent from the
	// design. Paper types pair by APPL_X_PAPERTYPE and by the package's own paper
	// types; a style sheet pairs by the repository listing alone, because a
	// package does not carry every sheet an application owns.
	appendResources("style_sheet", graphObjectsToObjectRefs("style_sheet", tree.StyleSheets))
	appendResources("style_sheet", tree.ReferencedStyleSheets)
	appendResources("cascading_style", tree.ReferencedCascadingStyles)
	appendResources("message_type", tree.ReferencedMessageTypes)
	appendResources("font_face", tree.ReferencedFontFaces)
	appendResources("paper_type", graphObjectsToObjectRefs("paper_type", tree.PaperTypes))
	appendResources("paper_type", tree.ReferencedPaperTypes)
	appendResources("container_design", tree.ReferencedContainerLabels)
	// Page templates are the ninth set, and not only a pairing one. A page
	// template's OI and a page's OI are different identity spaces that share
	// numbers, so composing an inline rule's owner label when the owner is a
	// component on a template needs to know which rows this document proves -
	// without them the composition would be a guess between two objects. The
	// closure already resolved every referenced template; dropping them here
	// left both the pairing and the labels undone.
	appendResources("page_template", tree.ReferencedPageTemplates)
	// A design layer is a tenth set, and a package keeps one object per layer. A
	// layer is named by the components placed on a page template, so the set must be
	// published for the layers that template's components name. The word here is the
	// one ObjectTypeFromLabel gives the package's "Design Layer" class.
	appendResources("design_layer", tree.ReferencedDesignLayers)
	// A named flow is an eleventh set. The closure already resolved every one a
	// component, page frame or section of the application names - through
	// COMPONENT.NAMEDFLOW_OI, PAGEFRAME.NAMEDFLOW_OI and SECTION.NAMEDFLOW_OI -
	// and `app content-tree` already listed them under `referenced_named_flows`.
	// The word is `flow_target` because that is what a package calls the class: the
	// report-label table gives type 218 NAMED_FLOW the label "Flow Target", and
	// `ccmlens-package` reports a catalog row of that type under it, while the
	// repository's own kind is named_flow. Choosing the repository's word would put
	// one design object two spellings apart, which is the defect the contract's
	// one-vocabulary rule exists to prevent.
	appendResources("flow_target", tree.ReferencedNamedFlows)
	return ApplicationSnapshotInventories{
		Variables: withVariableCalculation(snapshotInventory("variable", variables), tree.Variables),
		Rules:     snapshotInventory("rule", tree.ReferencedRules),
		Functions: snapshotInventory("function", tree.ReferencedFunctions),
		Resources: uniqueSortedInventory(resources),
	}
}

// withVariableCalculation attaches the calculation settings the content tree
// already read.
//
// It runs after the inventory is deduplicated rather than inside the mapping,
// because the same variable reaches the inventory twice - once as a resolved
// reference, which carries no settings, and once from the application's own
// variable list, which does - and the deduplication keeps whichever sorted
// first. Attaching afterwards by OI makes the settings independent of which
// copy survived.
//
// A variable the application does not list keeps a nil group. That is the
// honest answer: its columns were never selected, and an empty group would say
// the repository holds no calculation for it.
func withVariableCalculation(items []SnapshotInventoryItem, variables []ApplicationVariable) []SnapshotInventoryItem {
	if len(variables) == 0 {
		return items
	}
	byOI := make(map[int64]SnapshotVariableCalculation, len(variables))
	for _, variable := range variables {
		if variable.OI == 0 {
			continue
		}
		byOI[variable.OI] = SnapshotVariableCalculation{
			Method:      variable.Calculation,
			ComputeTime: variable.ComputeTime,
			PostSort:    variable.PostSort,
		}
	}
	for index := range items {
		calculation, ok := byOI[items[index].OI]
		if !ok {
			continue
		}
		items[index].Calculation = &calculation
	}
	return items
}

func snapshotInventory(kind string, refs []ObjectRef) []SnapshotInventoryItem {
	items := make([]SnapshotInventoryItem, 0, len(refs))
	for _, ref := range refs {
		items = append(items, snapshotInventoryItem(kind, ref))
	}
	return uniqueSortedInventory(items)
}

func snapshotInventoryItem(kind string, ref ObjectRef) SnapshotInventoryItem {
	return SnapshotInventoryItem{Kind: kind, Name: ref.Name, OI: ref.OI, Version: ref.Version,
		Status: ref.StatusLabel, ApprovedVersionMissing: ref.ApprovedVersionMissing}
}

func uniqueSortedInventory(items []SnapshotInventoryItem) []SnapshotInventoryItem {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Kind != items[j].Kind {
			return items[i].Kind < items[j].Kind
		}
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		if items[i].OI != items[j].OI {
			return items[i].OI < items[j].OI
		}
		return items[i].Version < items[j].Version
	})
	result := make([]SnapshotInventoryItem, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		key := fmt.Sprintf("%s:%d:%d", item.Kind, item.OI, item.Version)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, item)
	}
	return result
}

func snapshotContentOwnerKey(location ContentTextLocation) string {
	if len(location.Libraries) > 0 {
		owner := location.Libraries[len(location.Libraries)-1]
		return snapshotOwnerKey("component", owner.OI, owner.Version)
	}
	if location.Paragraph != nil {
		return snapshotOwnerKey("paragraph", location.Paragraph.OI, location.Paragraph.Version)
	}
	if location.Page != nil {
		kind := "page"
		if location.OwnerKind == "view_page" {
			kind = "view"
		}
		return snapshotOwnerKey(kind, location.Page.OI, location.Page.Version)
	}
	return ""
}

func snapshotNodeOwnerKey(node ApplicationSnapshotNode) string {
	return snapshotOwnerKey(node.Kind, node.OI, node.Version)
}

func snapshotOwnerKey(kind string, oi, _ int64) string {
	return fmt.Sprintf("%s:%d", kind, oi)
}

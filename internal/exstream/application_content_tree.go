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

func (s Store) ApplicationContentTree(ctx context.Context, name, mode string, maxDepth int) (ApplicationContentTree, error) {
	s = s.WithMode(mode)
	// One memo for the whole walk: the owner sets the resource reads cover grow
	// twice - once with what the resource reads name, and once with what the
	// owners they name hold - and the second read of a set must not re-ask the
	// batched readers for owners the first read already covered.
	s = s.withContentTreeScanMemo()
	if maxDepth < 0 {
		maxDepth = 0
	}
	app, err := s.selectApplicationProperties(ctx, name, mode)
	if err != nil {
		return ApplicationContentTree{}, err
	}
	app.LocaleName, _ = s.localeName(ctx, app.LocaleOI)
	result := ApplicationContentTree{
		Application: app,
		Mode:        mode,
		MaxDepth:    maxDepth,
	}
	uniqueRefs := newContentTreeUniqueRefs()
	var resourceOwners contentTreeResourceOwners

	result.OutputQueues, err = s.graphObjects(ctx, "APPL_X_QUEUE", "OUTPUT_QUEUE", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	if err := s.enrichOutputQueueGraphObjects(ctx, result.OutputQueues); err != nil {
		return result, err
	}
	result.Summary.OutputQueues = len(result.OutputQueues)

	result.DataFiles, err = s.graphObjects(ctx, "APPL_X_DATAFILE", "EX_DATAFILE", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	if err := s.enrichDataFileGraphObjects(ctx, result.DataFiles); err != nil {
		return result, err
	}
	result.Summary.DataFiles = len(result.DataFiles)

	result.StyleSheets, err = s.graphObjects(ctx, "APPL_X_STYLESHEET", "STYLE_SHEET", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	result.Summary.StyleSheets = len(result.StyleSheets)

	result.PaperTypes, err = s.graphObjects(ctx, "APPL_X_PAPERTYPE", "E_PAPERTYPE", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	result.Summary.PaperTypes = len(result.PaperTypes)

	result.Campaigns, err = s.graphObjects(ctx, "APPL_X_CAMPAIGN", "CAMPAIGN", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	result.Summary.Campaigns = len(result.Campaigns)

	result.IncludedApps, err = s.graphObjects(ctx, "APPL_X_APPL", "APPLICATION", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	result.Summary.IncludedApps = len(result.IncludedApps)
	result.IncludedByApps, err = s.applicationIncludedBy(ctx, app.OI, mode)
	if err != nil {
		return result, err
	}
	result.Summary.IncludedByApps = len(result.IncludedByApps)
	result.SearchKeys, err = s.applicationSearchKeys(ctx, app.ApplicationVersion)
	if err != nil {
		return result, err
	}
	result.Summary.SearchKeys = len(result.SearchKeys)
	result.BarcodePrefixes, err = s.applicationBarcodePrefixes(ctx, app.ApplicationVersion)
	if err != nil {
		return result, err
	}
	result.Summary.BarcodePrefixes = len(result.BarcodePrefixes)

	result.Variables, err = s.applicationVariables(ctx, app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	result.Summary.ApplicationVars = len(result.Variables)
	for _, variable := range result.Variables {
		if variable.OI != 0 {
			uniqueRefs.add(ComponentFinding{Kind: "variable", DXFElement: componentFindingDXFElement("variable"), DXFReference: componentFindingDXFReference("variable"), OI: variable.OI})
		}
	}

	docs, err := s.graphObjects(ctx, "APPL_X_DOCUMENT", "DOCUMENT", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	result.ReferencedDocuments = graphObjectsToObjectRefs("document", docs)
	documentNames := make([]string, 0, len(docs))
	for _, graphDoc := range docs {
		if graphDoc.Name != "" {
			documentNames = append(documentNames, graphDoc.Name)
		}
	}
	s.prefetchContentTreeDocuments(ctx, documentNames, mode)
	for _, graphDoc := range docs {
		if graphDoc.Name == "" {
			continue
		}
		description, err := s.documentContentTreeDescription(ctx, graphDoc.Name, mode, maxDepth)
		if err != nil {
			return result, err
		}
		// Relation loaders batch owners and populate the Store cache. Loading a
		// document's section refs together avoids repeating the same relation
		// query family once for every paragraph during the traversal below.
		if _, err := s.componentRelationFindings(ctx, contentTreeSectionComponentRefs(description.Sections)); err != nil {
			return result, err
		}
		if description.Document.OI != 0 && description.Document.Version != 0 {
			resourceOwners.Documents = append(resourceOwners.Documents, objectVersion{OI: description.Document.OI, Version: description.Document.Version})
		}
		doc := ContentTreeDocument{
			Document: description.Document,
			Pages:    description.Pages,
		}
		addStringRef(uniqueRefs, "rule", doc.Document.RuleOI)
		addStringRef(uniqueRefs, "message", doc.Document.BackPageOI)
		result.Summary.Documents++
		result.Summary.Pages += len(description.Pages)
		result.Summary.DocMessageUses += len(description.Pages)
		for i := range doc.Pages {
			page := &doc.Pages[i]
			addPageSupportRefs(uniqueRefs, *page)
			if page.SourceTable == "MESSAGE" && page.OI != 0 {
				result.Summary.MessagePages++
				uniqueRefs.add(ComponentFinding{Kind: "message", DXFElement: componentFindingDXFElement("message"), DXFReference: componentFindingDXFReference("message"), OI: page.OI})
				result.ReferencedPages = mergeObjectRefs(result.ReferencedPages, []ObjectRef{documentPageObjectRef(*page)})
				resourceOwners.Pages = append(resourceOwners.Pages, objectVersion{OI: page.OI, Version: page.Version})
			}
			result.Summary.LayoutFrames += len(page.Frames)
			components := page.Components
			page.Components = components
			result.Summary.PageComponents += len(components)
			addContentComponentSummary(&result.Summary, uniqueRefs, components)
		}
		doc.Sections, err = s.applicationContentTreeSections(ctx, description.Sections, maxDepth, &result.Summary, uniqueRefs, &resourceOwners)
		if err != nil {
			return result, err
		}
		result.Documents = append(result.Documents, doc)
	}

	views, err := s.applicationContentTreeViews(ctx, app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	result.Views = views
	result.Summary.ViewPages += len(views)
	// The output devices the application's own columns register at OUTDEV: the TC
	// preview pointer and each view's preview device.
	result.ReferencedOutputDevices = mergeObjectRefs(result.ReferencedOutputDevices, objectRefPointerSlice(app.TCPreviewPointer))
	var viewDeviceOIs []int64
	for _, view := range views {
		result.ReferencedContainerLabels = mergeObjectRefs(result.ReferencedContainerLabels, []ObjectRef{applicationViewContainerLabelObjectRef(view.View)})
		if oi := parseInt(view.View.OutputOI); oi != 0 {
			viewDeviceOIs = append(viewDeviceOIs, oi)
		}
	}
	viewDevices, err := s.resolveOIs(ctx, "output_device", "OUTDEV", viewDeviceOIs)
	if err != nil {
		return result, err
	}
	result.ReferencedOutputDevices = mergeObjectRefs(result.ReferencedOutputDevices, viewDevices)

	uniqueRefs.apply(&result.Summary)
	result.Summary.UniqueDocuments = len(result.ReferencedDocuments)
	result.Summary.UniquePages = len(result.ReferencedPages)
	if err := s.resolveContentTreeReferences(ctx, &result, uniqueRefs); err != nil {
		return result, err
	}
	resourceOwners.Applications = []objectVersion{{OI: app.OI, Version: app.Version}}
	resourceOwners.OutputQueues = graphObjectsToObjectVersions(result.OutputQueues)
	resourceOwners.DataFiles = graphObjectsToObjectVersions(result.DataFiles)
	resourceOwners.Campaigns = graphObjectsToObjectVersions(result.Campaigns)
	resourceOwners.PageTemplates = objectRefsToObjectVersions(result.ReferencedPageTemplates)
	resourceOwners.Templates = objectRefsToObjectVersions(result.ReferencedTemplates)
	resourceOwners.Libraries = objectRefsToObjectVersions(result.ReferencedLibraries)
	resourceOwners.Variables = objectRefsToObjectVersions(result.ReferencedVariables)
	resourceOwners.Rules = objectRefsToObjectVersions(result.ReferencedRules)
	resourceOwners.Functions = objectRefsToObjectVersions(result.ReferencedFunctions)
	if err := s.addContentTreeResourceRefs(ctx, &result, resourceOwners); err != nil {
		return result, err
	}
	// The resource reads above name design objects the hierarchy never enters: an
	// output queue's message, a campaign's message, a page template no view opens.
	// Their own rule column was read with the resource reads; what their components
	// hold is read here, and the references that yields are resolved by the same
	// pass. What those references name is not read again as owners: this walk closes
	// over one round of owners, not to a fixed point.
	if err := s.contentTreeUnenteredOwnerRefs(ctx, &result, uniqueRefs, resourceOwners, maxDepth); err != nil {
		return result, err
	}
	if err := s.resolveContentTreeReferences(ctx, &result, uniqueRefs); err != nil {
		return result, err
	}
	// The owners the read above reached keep the relations a walked owner keeps:
	// a library component placed only on a page template holds its rule, variable
	// and style lists in the same rows a walked one does, and a design layer a
	// page template's component names keeps its rule in DESIGN_LAYER.RULE_OI.
	// Those lookups run over the sets the read enlarged, and their references are
	// resolved by the pass that follows.
	if err := s.contentTreeLateOwnerRefs(ctx, &result); err != nil {
		return result, err
	}
	// A carried message's own paper type, the variable that selects it and its barcodes
	// join the answer here, after every route that reads the objects it names, so an
	// object another route already published keeps the entry that route gave it.
	if err := s.contentTreeUnenteredMessageMediaRefs(ctx, &result, resourceOwners); err != nil {
		return result, err
	}
	// The paper slots of the bin contents this answer selected join at the same point,
	// because a paper a page, a page template, or a message already named must keep the
	// entry that route published and only a paper no other row names may be added here.
	if err := runContentTreeResourceRefLookups(s, ctx, &result, resourceOwners, contentTreeLateResourceRefLookups); err != nil {
		return result, err
	}
	// A barcode's own two fonts and the variables its build parts name join the answer
	// here as well: the carried message above is the last route that adds a barcode, and
	// the dependency closure has settled, so these reads add objects without moving an
	// entry another route published.
	if err := s.contentTreeBarcodeOwnedRefs(ctx, &result, resourceOwners); err != nil {
		return result, err
	}
	if err := s.resolveContentTreeReferences(ctx, &result, uniqueRefs); err != nil {
		return result, err
	}
	if err := s.dropUnheldContainerLabels(ctx, &result); err != nil {
		return result, err
	}
	finalizeContentTreeReferenceOrder(&result)
	countContentTreeReferences(&result)
	populateApplicationContentTreeReferences(&result)
	result.LifecycleFindings = approvalGapFindings(objectRefLists(&result))
	result.Summary.ApprovalGaps = len(result.LifecycleFindings)
	return result, nil
}

func contentTreeSectionComponentRefs(sections []DocumentSection) []ComponentRef {
	var result []ComponentRef
	for _, section := range sections {
		result = append(result, section.ComponentRefs...)
		result = append(result, contentTreeSectionComponentRefs(section.Sections)...)
	}
	return result
}

func componentRefsByParagraph(refs []ComponentRef) map[int64][]ComponentRef {
	result := make(map[int64][]ComponentRef)
	for _, ref := range refs {
		if ref.ParagraphOI == 0 {
			continue
		}
		result[ref.ParagraphOI] = append(result[ref.ParagraphOI], ref)
	}
	return result
}

func (s Store) applicationContentTreeSections(ctx context.Context, sections []DocumentSection, maxDepth int, summary *ContentTreeSummary, uniqueRefs *contentTreeUniqueRefs, resourceOwners *contentTreeResourceOwners) ([]ContentTreeSection, error) {
	var result []ContentTreeSection
	for _, section := range sections {
		addSectionSupportRefs(uniqueRefs, section)
		if section.OI != 0 && section.Version != 0 {
			resourceOwners.Sections = append(resourceOwners.Sections, objectVersion{OI: section.OI, Version: section.Version})
		}
		sectionSummary := section
		sectionSummary.Paragraphs = nil
		sectionSummary.Sections = nil
		sectionSummary.ComponentRefs = nil
		sectionSummary.ComponentFindings = nil
		contentTreeSection := ContentTreeSection{Section: sectionSummary}
		componentRefs := componentRefsByParagraph(section.ComponentRefs)
		if err := s.prefetchComponentFindings(ctx, section.ComponentRefs, 0); err != nil {
			return result, err
		}
		summary.Sections++
		for _, paragraph := range section.Paragraphs {
			if paragraph.SourceTable == "MESSAGE" && paragraph.OI != 0 && paragraph.Version != 0 {
				resourceOwners.Paragraphs = append(resourceOwners.Paragraphs, objectVersion{OI: paragraph.OI, Version: paragraph.Version})
			}
			contentTreeParagraph := ContentTreeParagraph{Paragraph: paragraph}
			components, err := s.contentComponents(ctx, componentRefs[paragraph.RefOI], paragraph.RefOI, 0, maxDepth, map[string]bool{})
			if err != nil {
				return result, err
			}
			contentTreeParagraph.Components = components
			summary.Paragraphs++
			addContentComponentSummary(summary, uniqueRefs, components)
			contentTreeSection.Paragraphs = append(contentTreeSection.Paragraphs, contentTreeParagraph)
		}
		children, err := s.applicationContentTreeSections(ctx, section.Sections, maxDepth, summary, uniqueRefs, resourceOwners)
		if err != nil {
			return result, err
		}
		contentTreeSection.Sections = children
		result = append(result, contentTreeSection)
	}
	return result, nil
}

// applicationContentTreeViews reads the design views an application declares:
// the interactive set (APPL_X_EMPDESIGN) and the author set (APPL_X_COMDESPREV).
//
// A view references a container design, which is registered at CONTAINER_LABEL,
// so it is not a page or a page template and owns no frames or components.
// COMPONENT rows exist only for MESSAGE, LIBRARYCOMPONENT and PAGETEMPLATE
// owners, and CONTAINER_LABEL is registered as no component owner: reading a
// view's number in the page space walked the frames and components of a page
// that merely shares the number. The design itself enters the closure as a
// referenced container label, which is what the snapshot pairs with the
// package's own Container Design objects.
func (s Store) applicationContentTreeViews(ctx context.Context, app ApplicationVersion, mode string) ([]ContentTreeView, error) {
	interactiveViews, err := s.applicationViewRefs(ctx, "APPL_X_EMPDESIGN", app, mode, false)
	if err != nil {
		return nil, err
	}
	authorViews, err := s.applicationViewRefs(ctx, "APPL_X_COMDESPREV", app, mode, true)
	if err != nil {
		return nil, err
	}
	refs := append(append([]ApplicationViewRef(nil), interactiveViews...), authorViews...)
	result := make([]ContentTreeView, 0, len(refs))
	for _, viewRef := range refs {
		result = append(result, ContentTreeView{View: viewRef})
	}
	return result, nil
}

type contentTreeResourceOwners struct {
	Applications  []objectVersion
	Documents     []objectVersion
	OutputQueues  []objectVersion
	DataFiles     []objectVersion
	Campaigns     []objectVersion
	Pages         []objectVersion
	Sections      []objectVersion
	Paragraphs    []objectVersion
	PageTemplates []objectVersion
	Templates     []objectVersion
	Libraries     []objectVersion
	Variables     []objectVersion
	Rules         []objectVersion
	Functions     []objectVersion
}

type objectVersion struct {
	OI      int64
	Version int64
}

func objectRefsToObjectVersions(refs []ObjectRef) []objectVersion {
	result := make([]objectVersion, 0, len(refs))
	for _, ref := range refs {
		if ref.OI == 0 || ref.Version == 0 {
			continue
		}
		result = append(result, objectVersion{OI: ref.OI, Version: ref.Version})
	}
	return result
}

func graphObjectsToObjectVersions(refs []GraphObject) []objectVersion {
	result := make([]objectVersion, 0, len(refs))
	for _, ref := range refs {
		if ref.OI == 0 || ref.Version == 0 {
			continue
		}
		result = append(result, objectVersion{OI: ref.OI, Version: ref.Version})
	}
	return result
}

func graphObjectsToObjectRefs(kind string, refs []GraphObject) []ObjectRef {
	result := make([]ObjectRef, 0, len(refs))
	for _, ref := range refs {
		if ref.OI == 0 {
			continue
		}
		result = append(result, ObjectRef{
			Role:           kind,
			DXFElement:     objectRefDXFElement(kind),
			DXFReference:   objectRefDXFReference(kind),
			OI:             ref.OI,
			Version:        ref.Version,
			DisplayVersion: ref.DisplayVersion,
			Name:           ref.Name,
			Status:         ref.Status,
			StatusLabel:    ref.StatusLabel,
		})
	}
	return result
}

func documentPageObjectRef(page DocumentPage) ObjectRef {
	return ObjectRef{
		Role:           "page",
		DXFElement:     objectRefDXFElement("page"),
		DXFReference:   objectRefDXFReference("page"),
		OI:             page.OI,
		Version:        page.Version,
		DisplayVersion: page.DisplayVersion,
		Name:           page.Name,
		Status:         page.Status,
		StatusLabel:    page.StatusLabel,
	}
}

func applicationViewContainerLabelObjectRef(view ApplicationViewRef) ObjectRef {
	kind := "container_label"
	// A label number with no CONTAINER_LABEL row keeps its stored OI and no name.
	// The view states the number it stores; dropUnheldContainerLabels keeps that
	// entry out of referenced_container_labels, which names objects.
	oi := view.OI
	if oi == 0 {
		oi = view.RefOI
	}
	return ObjectRef{
		Role:           "application_" + view.Role,
		DXFElement:     objectRefDXFElement(kind),
		DXFReference:   objectRefDXFReference(kind),
		OI:             oi,
		Version:        view.Version,
		DisplayVersion: view.DisplayVersion,
		Name:           view.Name,
		Status:         view.Status,
		StatusLabel:    view.StatusLabel,
	}
}

// dropUnheldContainerLabels drops every referenced container design the repository
// holds no CONTAINER_LABEL row for.
//
// Three routes reach a container design and each one stores a number that may name
// a row the repository no longer stores: a view's APPL_X_EMPDESIGN.REF_OI, a barcode
// prefix's APPL_X_BCAPRE.REF_OI, and a message's MESSAGE_X_CONTLABL.REF_OI. The
// three all resolve to the label's name and say nothing when there is none, so a
// number with no row arrives here as an entry with an OI and no name.
//
// A stored zero is dropped too. Zero is what a view stores when it names no
// container design, so it names no row either; dropping it is the same rule as for
// any other number the repository does not hold.
//
// It is dropped rather than listed because the list names objects, and a reference
// with no target is not one. The number stays visible where it is a fact about the
// row that stores it - in `views` and in `barcode_prefixes`.
func (s Store) dropUnheldContainerLabels(ctx context.Context, result *ApplicationContentTree) error {
	refs := result.ReferencedContainerLabels
	if len(refs) == 0 {
		return nil
	}
	ois := make([]int64, 0, len(refs))
	for _, ref := range refs {
		if ref.OI != 0 {
			ois = append(ois, ref.OI)
		}
	}
	held, err := s.readReferenceHeaders(ctx, "CONTAINER_LABEL", ois)
	if err != nil {
		return err
	}
	holds := make(map[int64]bool, len(held))
	for _, header := range held {
		holds[header.OI] = true
	}
	kept := make([]ObjectRef, 0, len(refs))
	for _, ref := range refs {
		if holds[ref.OI] {
			kept = append(kept, ref)
		}
	}
	result.ReferencedContainerLabels = kept
	return nil
}

func (s Store) addContentTreeResourceRefs(ctx context.Context, result *ApplicationContentTree, owners contentTreeResourceOwners) error {
	// The dependency closure below repeats every read as its owner set grows.
	// The memo is scoped to this walk, so each round reads only the owners the
	// previous round did not cover.
	s = s.withContentTreeScanMemo()
	var err error
	editableProperties, editablePropertyVariables, editablePropertyFields, editablePropertyFunctions, editablePropertyRoles, err := s.contentTreeEditablePropertyResources(ctx, owners)
	if err != nil {
		return err
	}
	result.ReferencedVariables = mergeObjectRefs(result.ReferencedVariables, editablePropertyVariables)
	result.ReferencedFields = mergeObjectRefs(result.ReferencedFields, editablePropertyFields)
	result.ReferencedFunctions = mergeObjectRefs(result.ReferencedFunctions, editablePropertyFunctions)
	result.ReferencedInternalRoles = mergeObjectRefs(result.ReferencedInternalRoles, editablePropertyRoles)
	result.ReferencedEditableProperties = mergeObjectRefs(result.ReferencedEditableProperties, editableProperties)

	for _, item := range result.SearchKeys {
		result.ReferencedVariables = mergeObjectRefs(result.ReferencedVariables, objectRefPointerSlice(item.Variable))
		result.ReferencedPages = mergeObjectRefs(result.ReferencedPages, objectRefPointerSlice(item.Page))
	}
	if err := runContentTreeResourceRefLookups(s, ctx, result, owners, contentTreeInitialResourceRefLookups); err != nil {
		return err
	}
	result.pageMessageTypes, err = s.contentTreeHierarchyRelationRefs(ctx, owners.Pages, "MESSAGE_X_MSGTYPE", "message_type", "MESSAGETYPE", "page_message_type")
	if err != nil {
		return err
	}
	result.paragraphMessageTypes, err = s.contentTreeHierarchyRelationRefs(ctx, owners.Paragraphs, "MESSAGE_X_MSGTYPE", "message_type", "MESSAGETYPE", "paragraph_message_type")
	if err != nil {
		return err
	}
	result.pageResourceRefs, result.paragraphResourceRefs, err = s.contentTreeHierarchyResourceRefs(ctx, owners.Pages, owners.Paragraphs)
	if err != nil {
		return err
	}

	if err := runContentTreeResourceRefLookups(s, ctx, result, owners, contentTreeSupportResourceRefLookups); err != nil {
		return err
	}
	for _, item := range result.BarcodePrefixes {
		result.ReferencedContainerLabels = mergeObjectRefs(result.ReferencedContainerLabels, objectRefPointerSlice(item.ContainerLabel))
		result.ReferencedOutputDevices = mergeObjectRefs(result.ReferencedOutputDevices, objectRefPointerSlice(item.OutputDevice))
	}
	for _, item := range result.SearchKeys {
		result.ReferencedSearchKeys = mergeObjectRefs(result.ReferencedSearchKeys, objectRefPointerSlice(item.LibrarySearchKey))
	}

	result.ReferencedFontFaces, err = s.contentTreeResourceRefsByTarget(ctx, contentTreeReverseResourceRelation{
		Targets:       result.ReferencedFonts,
		RelationTable: "FONTFACE_X_FONT",
		Kind:          "font_face",
		TargetTable:   "FONTFACE",
		Role:          "font_face_font",
	})
	if err != nil {
		return err
	}
	containerLabelStyleSheets, err := s.contentTreeResourceRefsByOwnerOI(ctx, contentTreeOwnerOIResourceRelation{
		Owners:        result.ReferencedContainerLabels,
		RelationTable: "CONTAINERLBL_X_CSS",
		Kind:          "cascading_style_sheet",
		TargetTable:   "CASCADING_STYLE",
		Role:          "container_label_cascading_style_sheet",
	})
	if err != nil {
		return err
	}
	result.ReferencedCascadingStyles = mergeObjectRefs(result.ReferencedCascadingStyles, containerLabelStyleSheets)

	if err := s.contentTreeLibraryComponentDirectRefs(ctx, result, owners.Libraries); err != nil {
		return err
	}

	if err := runContentTreeResourceRefLookups(s, ctx, result, owners, contentTreeDesignLayerResourceRefLookups); err != nil {
		return err
	}

	metadataRefs, metadataVariables, err := s.contentTreeMetadataVariableRefs(ctx, owners)
	if err != nil {
		return err
	}
	result.ReferencedMetadata = mergeObjectRefs(result.ReferencedMetadata, metadataRefs)
	result.MetadataVariables = mergeObjectRefs(result.MetadataVariables, metadataVariables)
	result.ReferencedVariables = mergeObjectRefs(result.ReferencedVariables, metadataVariables)

	if err := s.contentTreeDependencyClosure(ctx, result, owners); err != nil {
		return err
	}
	// Dependency expansion can discover logic/data objects that themselves carry
	// metadata values. Re-scan the completed closure so those references are not
	// lost merely because they were reached transitively.
	metadataOwners := owners
	metadataOwners.Variables = objectRefsToObjectVersions(result.ReferencedVariables)
	metadataOwners.Rules = objectRefsToObjectVersions(result.ReferencedRules)
	metadataOwners.Functions = objectRefsToObjectVersions(result.ReferencedFunctions)
	metadataOwners.DataFiles = append(metadataOwners.DataFiles, objectRefsToObjectVersions(result.ReferencedDataFiles)...)
	metadataRefs, metadataVariables, err = s.contentTreeMetadataVariableRefs(ctx, metadataOwners)
	if err != nil {
		return err
	}
	result.ReferencedMetadata = mergeObjectRefs(result.ReferencedMetadata, metadataRefs)
	result.MetadataVariables = mergeObjectRefs(result.MetadataVariables, metadataVariables)
	result.ReferencedVariables = mergeObjectRefs(result.ReferencedVariables, metadataVariables)

	return nil
}

// countContentTreeReferences publishes the answer's own counts, once every pass
// that can add a reference has run.
//
// The counts are read here rather than beside each lookup because the walk grows
// its references in more than one pass: a resource read names objects, an owner
// read names what those objects' owners hold, and the pass that follows resolves
// both. A count taken when a pass finishes is a count of what that pass found.
//
// uniqueRefs.apply runs once the traversal is complete and before the reads that
// follow it, so a family those reads enlarge is counted here from the list it
// published: the page templates an unentered page names, the library components
// those templates place, and the design layers those components name.
func countContentTreeReferences(result *ApplicationContentTree) {
	result.Summary.UniqueVariables = len(result.ReferencedVariables)
	result.Summary.UniqueEditableProperties = len(result.ReferencedEditableProperties)
	result.Summary.UniqueRules = len(result.ReferencedRules)
	result.Summary.UniqueFunctions = len(result.ReferencedFunctions)
	result.Summary.UniqueLibraries = len(result.ReferencedLibraries)
	result.Summary.UniqueMessages = len(result.ReferencedMessages)
	result.Summary.UniqueFields = len(result.ReferencedFields)
	result.Summary.UniqueHyperlinkAnchors = len(result.ReferencedHyperlinkAnchors)
	result.Summary.UniqueInternalRoles = len(result.ReferencedInternalRoles)
	result.Summary.UniqueDesignLayers = len(result.ReferencedDesignLayers)
	result.Summary.UniqueDataFiles = len(result.ReferencedDataFiles)
	result.Summary.UniqueOutputDevices = len(result.ReferencedOutputDevices)
	result.Summary.UniqueInserters = len(result.ReferencedInserters)
	result.Summary.UniqueBannerPages = len(result.ReferencedBannerPages)
	result.Summary.UniquePaperTypes = len(result.ReferencedPaperTypes)
	result.Summary.UniqueStyleSheets = len(result.ReferencedStyleSheets)
	result.Summary.UniquePageTemplates = len(result.ReferencedPageTemplates)
	result.Summary.UniqueStyles = len(result.ReferencedStyles)
	result.Summary.UniqueCascadingStyles = len(result.ReferencedCascadingStyles)
	result.Summary.UniqueMessageTypes = len(result.ReferencedMessageTypes)
	result.Summary.UniqueBarcodes = len(result.ReferencedBarcodes)
	result.Summary.UniqueSearchKeys = len(result.ReferencedSearchKeys)
	result.Summary.UniqueNamedColors = len(result.ReferencedNamedColors)
	result.Summary.UniqueColorFamilies = len(result.ReferencedColorFamilies)
	result.Summary.UniqueFonts = len(result.ReferencedFonts)
	result.Summary.UniqueFontFaces = len(result.ReferencedFontFaces)
	result.Summary.UniqueContainerLabels = len(result.ReferencedContainerLabels)
	result.Summary.UniqueMetadata = len(result.ReferencedMetadata)
	result.Summary.MetadataVariables = len(result.MetadataVariables)
}

// contentTreeHierarchyRelationRefs reads one reference per owner from a
// relation table.
//
// The rows of every owner batch are drained and closed before any target is
// read, and the targets are then resolved in one prefetch: reading them inside
// the open cursor needs a second connection per row, which a profile pinned to
// one connection cannot give.
// contentTreeLibraryComponentDirectRefs publishes the columns a LIBRARYCOMPONENT
// row names, through the read a walked page's library components already get.
//
// A library component keeps one style sheet and one rule of its own in its own
// columns. Reading those for whatever library components the closure carries -
// not only the ones a placed page drew on - keeps the route to them one route: a
// compiled package keeps each object on its own, so a reference published on one
// route and skipped on the other reads as an object only one side holds.
func (s Store) contentTreeLibraryComponentDirectRefs(ctx context.Context, result *ApplicationContentTree, libraries []objectVersion) error {
	refs, err := s.contentTreeColumnRefs(ctx, libraries, "LIBRARYCOMPONENT", []contentTreeColumnRef{
		{Column: "STYLESHEET_OI", Kind: "style_sheet", TargetTable: "STYLE_SHEET", Role: "library_component_style_sheet_direct"},
		{Column: "RULE_OI", Kind: "rule", TargetTable: "LIBRARYRULE", Role: "library_component_rule_direct"},
	})
	if err != nil {
		return err
	}
	for _, ref := range refs {
		switch ref.Role {
		case "library_component_style_sheet_direct":
			result.ReferencedStyleSheets = mergeObjectRefs(result.ReferencedStyleSheets, []ObjectRef{ref})
		case "library_component_rule_direct":
			result.ReferencedRules = mergeObjectRefs(result.ReferencedRules, []ObjectRef{ref})
		}
	}
	return nil
}

// contentTreeDependencyClosure expands a reference set until it stops growing.
//
// A variable names the variables it depends on, and a function or a data file
// stands behind a reference the same way, so a set read once can name owners
// whose own relations were never read. Every round reads the owners the previous
// round named, and the walk's scan memo keeps a round from re-reading what an
// earlier one covered.
func (s Store) contentTreeDependencyClosure(ctx context.Context, result *ApplicationContentTree, owners contentTreeResourceOwners) error {
	for {
		beforeVariables := len(result.ReferencedVariables)
		beforeFunctions := len(result.ReferencedFunctions)
		beforeDataFiles := len(result.ReferencedDataFiles)

		if err := runContentTreeResourceRefLookups(s, ctx, result, owners, contentTreeDependencyResourceRefLookups); err != nil {
			return err
		}

		if beforeVariables == len(result.ReferencedVariables) && beforeFunctions == len(result.ReferencedFunctions) && beforeDataFiles == len(result.ReferencedDataFiles) {
			return nil
		}
	}
}

func (s Store) contentTreeHierarchyRelationRefs(ctx context.Context, owners []objectVersion, relationTable, kind, targetTable, role string) (map[int64]ObjectRef, error) {
	result := map[int64]ObjectRef{}
	if len(owners) == 0 {
		return result, nil
	}
	exists, err := s.tableExists(ctx, relationTable)
	if err != nil || !exists {
		return result, err
	}
	related, err := s.contentTreeRelationRows(ctx, owners, relationTable)
	if err != nil {
		return result, err
	}
	if err := s.prefetchObjectRefs(ctx, kind, targetTable, relationRefOIs(related)); err != nil {
		return result, err
	}
	for _, related := range related {
		// The first row an owner has is the one it answers with.
		if _, held := result[related.OwnerOI]; held {
			continue
		}
		ref, err := s.lookupObjectRef(ctx, kind, targetTable, fmt.Sprintf("%s_%d", role, related.Seq), related.RefOI)
		if err != nil {
			return result, err
		}
		if ref.OI == 0 {
			ref = ObjectRef{Role: role, DXFElement: objectRefDXFElement(kind), DXFReference: objectRefDXFReference(kind), OI: related.RefOI}
		} else {
			ref.Role = role
		}
		result[related.OwnerOI] = ref
	}
	return result, nil
}

// contentTreeRelationRows reads the relation rows of a whole set of owners in
// bounded batches and hands them back drained, with every cursor closed.
func (s Store) contentTreeRelationRows(ctx context.Context, owners []objectVersion, relationTable string) ([]relationRef, error) {
	rows, err := s.readRelationRows(ctx, designmodel.RelationRead{Table: relationTable, Owners: relationOwners(owners), WithVersion: true, Fields: []string{"OWNER_OI", "SEQ_NUM", "REF_OI"}, NonNullReference: true, BatchSize: contentTreeChunkSize})
	if err != nil {
		return nil, err
	}
	return relationRefRows(rows)
}

func (s Store) contentTreeHierarchyResourceRefs(ctx context.Context, pageOwners, paragraphOwners []objectVersion) (map[string]map[int64][]ObjectRef, map[string]map[int64][]ObjectRef, error) {
	pageRefs := map[string]map[int64][]ObjectRef{}
	paragraphRefs := map[string]map[int64][]ObjectRef{}
	for _, relation := range []struct {
		table, kind, target, role string
	}{{"MESSAGE_X_STYLE", "style", "STYLES", "message_style"}, {"MESSAGE_X_COLOR", "named_color", "NAMED_COLOR", "message_named_color"}, {"MESSAGE_X_COLORFAM", "color_family", "COLOR_FAMILY", "message_color_family"}, {"MESSAGE_X_FONT", "font", "FONT", "message_font"}, {"MESSAGE_X_CONTLABL", "container_label", "CONTAINER_LABEL", "message_container_label"}} {
		refs, err := s.contentTreeHierarchyRelationRefLists(ctx, append(append([]objectVersion{}, pageOwners...), paragraphOwners...), relation.table, relation.kind, relation.target, relation.role)
		if err != nil {
			return nil, nil, err
		}
		for ownerOI, values := range refs {
			if containsObjectVersionOI(pageOwners, ownerOI) {
				if pageRefs[relation.kind] == nil {
					pageRefs[relation.kind] = map[int64][]ObjectRef{}
				}
				pageRefs[relation.kind][ownerOI] = values
			}
			if containsObjectVersionOI(paragraphOwners, ownerOI) {
				if paragraphRefs[relation.kind] == nil {
					paragraphRefs[relation.kind] = map[int64][]ObjectRef{}
				}
				paragraphRefs[relation.kind][ownerOI] = values
			}
		}
	}
	return pageRefs, paragraphRefs, nil
}

func containsObjectVersionOI(owners []objectVersion, oi int64) bool {
	for _, owner := range owners {
		if owner.OI == oi {
			return true
		}
	}
	return false
}

// contentTreeHierarchyRelationRefLists is contentTreeHierarchyRelationRefs for
// the relations where an owner reaches a list of targets rather than one.
func (s Store) contentTreeHierarchyRelationRefLists(ctx context.Context, owners []objectVersion, relationTable, kind, targetTable, role string) (map[int64][]ObjectRef, error) {
	result := map[int64][]ObjectRef{}
	if len(owners) == 0 {
		return result, nil
	}
	if exists, err := s.tableExists(ctx, relationTable); err != nil || !exists {
		return result, err
	}
	related, err := s.contentTreeRelationRows(ctx, owners, relationTable)
	if err != nil {
		return result, err
	}
	if err := s.prefetchObjectRefs(ctx, kind, targetTable, relationRefOIs(related)); err != nil {
		return result, err
	}
	for _, related := range related {
		ref, err := s.lookupObjectRef(ctx, kind, targetTable, fmt.Sprintf("%s_%d", role, related.Seq), related.RefOI)
		if err != nil {
			return result, err
		}
		if ref.OI == 0 {
			ref = ObjectRef{OI: related.RefOI, Role: role, DXFElement: objectRefDXFElement(kind), DXFReference: objectRefDXFReference(kind)}
		} else {
			ref.Role = role
			ref.DXFElement = objectRefDXFElement(kind)
			ref.DXFReference = objectRefDXFReference(kind)
		}
		values := result[related.OwnerOI]
		seen := false
		for _, existing := range values {
			if existing.OI == ref.OI {
				seen = true
				break
			}
		}
		if !seen {
			result[related.OwnerOI] = append(values, ref)
		}
	}
	return result, nil
}

func (s Store) contentTreeEditablePropertyResources(ctx context.Context, owners contentTreeResourceOwners) ([]ObjectRef, []ObjectRef, []ObjectRef, []ObjectRef, []ObjectRef, error) {
	var editableProperties []ObjectRef
	appendRefs := func(refs []ObjectRef) {
		editableProperties = mergeObjectRefs(editableProperties, refs)
	}

	refs, err := s.contentTreeColumnRefs(ctx, owners.Documents, "DOCUMENT", []contentTreeColumnRef{
		{Column: "EDITABLE_PROP_OI", Kind: "editable_property", TargetTable: "EDITABLE_PROPERTY", Role: "document_editable_property"},
	})
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	appendRefs(refs)

	messageOwners := append([]objectVersion{}, owners.Pages...)
	messageOwners = append(messageOwners, owners.Paragraphs...)
	refs, err = s.contentTreeColumnRefs(ctx, messageOwners, "MESSAGE", []contentTreeColumnRef{
		{Column: "EDITABLE_PROP_OI", Kind: "editable_property", TargetTable: "EDITABLE_PROPERTY", Role: "message_editable_property"},
	})
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	appendRefs(refs)

	refs, err = s.contentTreeColumnRefs(ctx, owners.Sections, "SECTION", []contentTreeColumnRef{
		{Column: "EDITABLE_PROP_OI", Kind: "editable_property", TargetTable: "EDITABLE_PROPERTY", Role: "section_editable_property"},
	})
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	appendRefs(refs)

	if len(editableProperties) == 0 {
		return nil, nil, nil, nil, nil, nil
	}
	variables, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
		{Owners: objectRefsToObjectVersions(editableProperties), RelationTable: "ED_PROP_X_VAR", Kind: "variable", TargetTable: "E_VARIABLE", Role: "editable_property_variable"},
	})
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	fields, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
		{Owners: objectRefsToObjectVersions(editableProperties), RelationTable: "ED_PROP_X_FIELD", Kind: "field", TargetTable: "FORM_FIELD", Role: "editable_property_field"},
	})
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	functions, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
		{Owners: objectRefsToObjectVersions(editableProperties), RelationTable: "ED_PROP_X_FUNC", Kind: "function", TargetTable: "EFUNCTION", Role: "editable_property_function"},
	})
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	roles, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
		{Owners: objectRefsToObjectVersions(editableProperties), RelationTable: "ED_PROP_X_IROLE", Kind: "internal_role", TargetTable: "INTERACTIVE_ROLE", Role: "editable_property_internal_role"},
	})
	return editableProperties, variables, fields, functions, roles, err
}

func (s Store) contentTreeMetadataVariableRefs(ctx context.Context, owners contentTreeResourceOwners) ([]ObjectRef, []ObjectRef, error) {
	if exists, err := s.tableExists(ctx, "OBJECT_X_METADATA"); err != nil || !exists {
		return nil, nil, err
	}
	metadataOwners := contentTreeMetadataOwners(owners)
	if len(metadataOwners) == 0 {
		return nil, nil, nil
	}
	const chunkSize = 50
	seen := map[int64]bool{}
	seenMetadata := map[int64]bool{}
	var result []ObjectRef
	var metadataResult []ObjectRef
	for start := 0; start < len(metadataOwners); start += chunkSize {
		end := start + chunkSize
		if end > len(metadataOwners) {
			end = len(metadataOwners)
		}
		ownersChunk := metadataOwners[start:end]
		keys := make([]rowstore.ComponentInventoryOwner, len(ownersChunk))
		for i, owner := range ownersChunk {
			keys[i] = rowstore.ComponentInventoryOwner{OI: owner.OI, Version: owner.Version, TN: owner.TypeNumber}
		}
		rows, _, err := s.readModel.TreeResources(ctx, rowstore.TreeResourceRead{Table: "OBJECT_X_METADATA", Direction: rowstore.TreeResourceMetadata, Owners: keys})
		if err != nil {
			return nil, result, err
		}
		var variableOIs []int64
		for _, row := range rows {
			metadataOI := parseInt(row.Text("REF_OI"))
			if metadataOI != 0 && !seenMetadata[metadataOI] {
				seenMetadata[metadataOI] = true
				metadataResult = append(metadataResult, ObjectRef{Role: "metadata_value", DXFElement: objectRefDXFElement("metadata"), DXFReference: objectRefDXFReference("metadata"), OI: metadataOI})
			}
			oi := parseInt(row.Text("VALUE_VARIABLE_OI"))
			if oi != 0 && !seen[oi] {
				seen[oi] = true
				variableOIs = append(variableOIs, oi)
			}
		}
		for _, oi := range variableOIs {
			ref, err := s.lookupObjectRef(ctx, "variable", "E_VARIABLE", "metadata_value_variable", oi)
			if err != nil {
				return nil, result, err
			}
			result = append(result, ref)
		}
	}
	for i := range metadataResult {
		resolved, err := s.lookupObjectRef(ctx, "metadata", "METADATA", "metadata_value", metadataResult[i].OI)
		if err != nil {
			return nil, result, err
		}
		if resolved.OI != 0 {
			metadataResult[i] = resolved
		}
	}
	return metadataResult, result, nil
}

type contentTreeMetadataOwner struct {
	objectVersion
	TypeNumber string
}

func contentTreeMetadataOwners(owners contentTreeResourceOwners) []contentTreeMetadataOwner {
	result := make([]contentTreeMetadataOwner, 0)
	add := func(typeNumber string, values []objectVersion) {
		for _, value := range values {
			if value.OI == 0 || value.Version == 0 {
				continue
			}
			result = append(result, contentTreeMetadataOwner{objectVersion: value, TypeNumber: typeNumber})
		}
	}
	// OBJECT_X_METADATA is polymorphic: OI/version pairs are not unique across
	// object families, so each lookup must retain the Exstream owner type.
	add("1", owners.Applications)
	add("2", owners.OutputQueues)
	// Paragraph display type TN205 maps to MESSAGE TN21 before scoped metadata is
	// fetched. Pages and paragraphs share the mapping.
	add("21", owners.Paragraphs)
	add("21", owners.Pages)
	add("87", owners.Libraries)
	add("159", owners.Functions)
	add("175", owners.PageTemplates)
	add("206", owners.Sections)

	seen := map[string]bool{}
	unique := make([]contentTreeMetadataOwner, 0, len(result))
	for _, owner := range result {
		key := owner.TypeNumber + ":" + strconv.FormatInt(owner.OI, 10) + ":" + strconv.FormatInt(owner.Version, 10)
		if seen[key] {
			continue
		}
		seen[key] = true
		unique = append(unique, owner)
	}
	return unique
}

// Finalize only the set-like inventories, after the dependency closure is complete.
// Hierarchy and sequence-bearing relationships retain their traversal order.
func finalizeContentTreeReferenceOrder(result *ApplicationContentTree) {
	for _, refs := range [][]ObjectRef{
		result.ReferencedDocuments,
		result.ReferencedPages,
		result.ReferencedVariables,
		result.ReferencedEditableProperties,
		result.ReferencedRules,
		result.ReferencedFunctions,
		result.ReferencedLibraries,
		result.ReferencedMessages,
		result.ReferencedMetadata,
		result.ReferencedDataFiles,
		result.ReferencedOutputDevices,
		result.ReferencedBinContents,
		result.ReferencedFields,
		result.ReferencedHyperlinkAnchors,
		result.ReferencedInternalRoles,
		result.ReferencedDesignLayers,
		result.ReferencedBannerPages,
		result.ReferencedInserters,
		result.ReferencedLanguages,
		result.ReferencedPaperTypes,
		result.ReferencedStyleSheets,
		result.ReferencedStyles,
		result.ReferencedCascadingStyles,
		result.ReferencedPageTemplates,
		result.ReferencedTemplates,
		result.ReferencedMessageTypes,
		result.ReferencedNamedFlows,
		result.ReferencedBarcodes,
		result.ReferencedSearchKeys,
		result.ReferencedNamedColors,
		result.ReferencedColorFamilies,
		result.ReferencedFonts,
		result.ReferencedFontFaces,
		result.ReferencedContainerLabels,
	} {
		sort.Slice(refs, func(i, j int) bool {
			if refs[i].OI != refs[j].OI {
				return refs[i].OI < refs[j].OI
			}
			if refs[i].Version != refs[j].Version {
				return refs[i].Version < refs[j].Version
			}
			return objectRefMergeKey(refs[i]) < objectRefMergeKey(refs[j])
		})
	}
}

// contentTreeReferenceFamilies names every family of reference the closure
// collects by number: the word the answer publishes it under, the table that
// stores it, the set the closure filled with its numbers, and the list of the
// answer that holds the resolved references. One list drives every resolve pass,
// so a family cannot be resolved in one pass and missed in the next.
var contentTreeReferenceFamilies = []struct {
	kind  string
	table string
	ois   func(*contentTreeUniqueRefs) []int64
	refs  func(*ApplicationContentTree) *[]ObjectRef
}{
	{kind: "variable", table: "E_VARIABLE", ois: (*contentTreeUniqueRefs).variableOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedVariables }},
	{kind: "rule", table: "LIBRARYRULE", ois: (*contentTreeUniqueRefs).ruleOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedRules }},
	{kind: "function", table: "EFUNCTION", ois: (*contentTreeUniqueRefs).functionOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedFunctions }},
	{kind: "library_component", table: "LIBRARYCOMPONENT", ois: (*contentTreeUniqueRefs).libraryOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedLibraries }},
	{kind: "message", table: "MESSAGE", ois: (*contentTreeUniqueRefs).messageOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedMessages }},
	{kind: "field", table: "FORM_FIELD", ois: (*contentTreeUniqueRefs).fieldOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedFields }},
	{kind: "hyperlink_anchor", table: "HYPERLINK_ANCHOR", ois: (*contentTreeUniqueRefs).hyperlinkAnchorOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedHyperlinkAnchors }},
	{kind: "internal_role", table: "INTERACTIVE_ROLE", ois: (*contentTreeUniqueRefs).internalRoleOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedInternalRoles }},
	{kind: "design_layer", table: "DESIGN_LAYER", ois: (*contentTreeUniqueRefs).designLayerOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedDesignLayers }},
	{kind: "language", table: "E_LANGUAGE", ois: (*contentTreeUniqueRefs).languageOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedLanguages }},
	{kind: "paper_type", table: "E_PAPERTYPE", ois: (*contentTreeUniqueRefs).paperTypeOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedPaperTypes }},
	{kind: "style_sheet", table: "STYLE_SHEET", ois: (*contentTreeUniqueRefs).styleSheetOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedStyleSheets }},
	{kind: "page_template", table: "PAGETEMPLATE", ois: (*contentTreeUniqueRefs).pageTemplateOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedPageTemplates }},
	{kind: "template", table: "E_TEMPLATE", ois: (*contentTreeUniqueRefs).templateOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedTemplates }},
	{kind: "message_type", table: "MESSAGETYPE", ois: (*contentTreeUniqueRefs).messageTypeOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedMessageTypes }},
	{kind: "named_flow", table: "NAMED_FLOW", ois: (*contentTreeUniqueRefs).namedFlowOIs, refs: func(result *ApplicationContentTree) *[]ObjectRef { return &result.ReferencedNamedFlows }}}

// resolveContentTreeReferences turns the numbers the closure collected into the
// named references the answer publishes. The walk calls it once its traversal is
// complete, and again after it has read what the owners the closure carries
// without placing hold, because that read collects numbers the first pass had not
// seen. Merging rather than replacing keeps the references the resource reads
// contributed.
func (s Store) resolveContentTreeReferences(ctx context.Context, result *ApplicationContentTree, uniqueRefs *contentTreeUniqueRefs) error {
	for _, family := range contentTreeReferenceFamilies {
		refs, err := s.resolveOIs(ctx, family.kind, family.table, family.ois(uniqueRefs))
		if err != nil {
			return err
		}
		*family.refs(result) = mergeObjectRefs(*family.refs(result), refs)
	}
	return nil
}

func mergeObjectRefs(primary, secondary []ObjectRef) []ObjectRef {
	seen := map[string]bool{}
	result := make([]ObjectRef, 0, len(primary)+len(secondary))
	for _, ref := range primary {
		key := objectRefMergeKey(ref)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, ref)
	}
	for _, ref := range secondary {
		key := objectRefMergeKey(ref)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, ref)
	}
	return result
}

func objectRefMergeKey(ref ObjectRef) string {
	if ref.OI != 0 {
		return ref.DXFReference + ":" + ref.DXFElement + ":" + strconv.FormatInt(ref.OI, 10)
	}
	return ref.DXFReference + ":" + ref.DXFElement + ":" + ref.Name
}

type contentTreeResourceRelation struct {
	Owners        []objectVersion
	RelationTable string
	TargetColumn  string
	Kind          string
	TargetTable   string
	Role          string
}

type contentTreeReverseResourceRelation struct {
	Targets       []ObjectRef
	RelationTable string
	TargetColumn  string
	Kind          string
	TargetTable   string
	Role          string
}

type contentTreeOwnerOIResourceRelation struct {
	Owners        []ObjectRef
	RelationTable string
	Kind          string
	TargetTable   string
	Role          string
}

type contentTreeColumnRef struct {
	Column      string
	Kind        string
	TargetTable string
	Role        string
}

func (s Store) contentTreeColumnRefs(ctx context.Context, owners []objectVersion, ownerTable string, refs []contentTreeColumnRef) ([]ObjectRef, error) {
	exists, err := s.tableExists(ctx, ownerTable)
	if err != nil || !exists || len(refs) == 0 {
		return nil, err
	}
	columnSet, err := s.tableColumnSet(ctx, ownerTable)
	if err != nil {
		return nil, err
	}

	filteredRefs := make([]contentTreeColumnRef, 0, len(refs))
	for _, ref := range refs {
		if columnSet[strings.ToUpper(ref.Column)] {
			filteredRefs = append(filteredRefs, ref)
		}
	}
	if len(filteredRefs) == 0 {
		return nil, nil
	}
	scanKey := "column|" + strings.ToUpper(ownerTable) + "|" + contentTreeColumnRefKey(filteredRefs)
	owners = s.contentTreeUnscannedOwners(scanKey, uniqueObjectVersions(owners))
	if len(owners) == 0 {
		return nil, nil
	}
	chunkSize := contentTreeChunkSize
	seenRefs := map[string]bool{}
	var result []ObjectRef
	for start := 0; start < len(owners); start += chunkSize {
		end := start + chunkSize
		if end > len(owners) {
			end = len(owners)
		}
		items, err := s.contentTreeColumnRefsChunk(ctx, owners[start:end], ownerTable, filteredRefs)
		if err != nil {
			return result, err
		}
		for _, item := range items {
			key := objectRefMergeKey(item)
			if seenRefs[key] {
				continue
			}
			seenRefs[key] = true
			result = append(result, item)
		}
	}
	s.markContentTreeOwnersScanned(scanKey, owners)
	return result, nil
}

// contentTreeColumnRefKey names one column-reference read, so the closure loop
// below a repeat of it can skip the owners it already answered for.
func contentTreeColumnRefKey(refs []contentTreeColumnRef) string {
	parts := make([]string, len(refs))
	for i, ref := range refs {
		parts[i] = strings.ToUpper(ref.Column) + ":" + ref.Kind + ":" + ref.TargetTable + ":" + ref.Role
	}
	return strings.Join(parts, ",")
}

// contentTreeChunkSize bounds one content-tree owner batch.
//
// It is the width whose answer matches the per-document walk, not a tuning
// knob. A reference that one owner reaches earlier wins the first-wins merge
// that labels it, and the width changes which owner that is.
const contentTreeChunkSize = 50

// contentTreeUnscannedOwners drops the owners this walk has already scanned for
// one read.
//
// The dependency closure runs until it stops growing, and each round walks
// every variable, rule and function found so far. A variable added in round
// three would otherwise have its relation rows read again in rounds four and
// five. The rows never change during a read, so a round only needs the owners it
// has not scanned yet, and the answer is the same because the callers merge
// every round's references together.
//
// The memo belongs to one closure walk, not to the store: an object description
// that asks the same reader for the same owners must still be answered, and it
// consumes the references directly instead of merging them into a growing set.
func (s Store) contentTreeUnscannedOwners(scanKey string, owners []objectVersion) []objectVersion {
	if s.scanMemo == nil || len(owners) == 0 {
		return owners
	}
	scanned := s.scanMemo.scans[scanKey]
	if scanned == nil {
		return owners
	}
	result := make([]objectVersion, 0, len(owners))
	for _, owner := range owners {
		if scanned[objectVersionKey(owner.OI, owner.Version)] {
			continue
		}
		result = append(result, owner)
	}
	return result
}

func (s Store) markContentTreeOwnersScanned(scanKey string, owners []objectVersion) {
	if s.scanMemo == nil || len(owners) == 0 {
		return
	}
	if s.scanMemo.scans == nil {
		s.scanMemo.scans = map[string]map[string]bool{}
	}
	scanned := s.scanMemo.scans[scanKey]
	if scanned == nil {
		scanned = map[string]bool{}
		s.scanMemo.scans[scanKey] = scanned
	}
	for _, owner := range owners {
		scanned[objectVersionKey(owner.OI, owner.Version)] = true
	}
}

func (s Store) contentTreeColumnRefsChunk(ctx context.Context, owners []objectVersion, ownerTable string, refs []contentTreeColumnRef) ([]ObjectRef, error) {
	if ownerTable == "APPLICATION" {
		return s.contentTreeApplicationColumnRefs(ctx, owners, refs)
	}
	if ownerTable == "MESSAGE" {
		return s.contentTreeMessageColumnRefs(ctx, owners, refs)
	}
	if ownerTable == "SECTION" {
		return s.contentTreeSectionColumnRefs(ctx, owners, refs)
	}
	if ownerTable == "DOCUMENT" {
		return s.contentTreeDocumentColumnRefs(ctx, owners, refs)
	}
	if ownerTable == "OUTPUT_QUEUE" {
		return s.contentTreeOutputQueueColumnRefs(ctx, owners, refs)
	}
	if len(owners) == 0 {
		return nil, nil
	}
	columns := make([]string, len(refs))
	for i, ref := range refs {
		columns[i] = ref.Column
	}
	rows, _, err := s.readModel.TreeResources(ctx, rowstore.TreeResourceRead{Table: ownerTable, Direction: rowstore.TreeResourceColumns, Owners: treeResourceOwners(owners), Columns: columns})
	if err != nil {
		return nil, err
	}
	result := make([]ObjectRef, 0, len(rows))
	for _, row := range rows {
		for _, field := range refs {
			if oi := parseInt(row.Text(field.Column)); oi != 0 {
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

func (s Store) contentTreeResourceRefsByTarget(ctx context.Context, relation contentTreeReverseResourceRelation) ([]ObjectRef, error) {
	return s.contentTreeResourceIDRefs(ctx, relation, rowstore.TreeResourceReverse)
}

func (s Store) contentTreeResourceRefsByOwnerOI(ctx context.Context, relation contentTreeOwnerOIResourceRelation) ([]ObjectRef, error) {
	return s.contentTreeResourceIDRefs(ctx, contentTreeReverseResourceRelation{Targets: relation.Owners, RelationTable: relation.RelationTable, Kind: relation.Kind, TargetTable: relation.TargetTable, Role: relation.Role}, rowstore.TreeResourceOwnerOI)
}

func (s Store) contentTreeResourceIDRefs(ctx context.Context, relation contentTreeReverseResourceRelation, direction rowstore.TreeResourceDirection) ([]ObjectRef, error) {
	exists, err := s.tableExists(ctx, relation.RelationTable)
	if err != nil || !exists {
		return nil, err
	}
	targetOIs := uniqueObjectRefOIs(relation.Targets)
	chunkSize := contentTreeChunkSize
	seenRefs := map[string]bool{}
	var result []ObjectRef
	for start := 0; start < len(targetOIs); start += chunkSize {
		end := start + chunkSize
		if end > len(targetOIs) {
			end = len(targetOIs)
		}
		refs, err := s.contentTreeResourceIDRefsChunk(ctx, relation, targetOIs[start:end], direction)
		if err != nil {
			return result, err
		}
		for _, ref := range refs {
			key := relation.Kind + ":" + strconv.FormatInt(ref.OI, 10)
			if seenRefs[key] {
				continue
			}
			seenRefs[key] = true
			result = append(result, ref)
		}
	}
	return result, nil
}

func (s Store) contentTreeResourceIDRefsChunk(ctx context.Context, relation contentTreeReverseResourceRelation, targetOIs []int64, direction rowstore.TreeResourceDirection) ([]ObjectRef, error) {
	if len(targetOIs) == 0 {
		return nil, nil
	}
	targetColumn := relation.TargetColumn
	if strings.TrimSpace(targetColumn) == "" {
		targetColumn = "REF_OI"
	}
	rows, _, err := s.readModel.TreeResources(ctx, rowstore.TreeResourceRead{Table: relation.RelationTable, TargetColumn: targetColumn, Direction: direction, IDs: targetOIs})
	if err != nil {
		return nil, err
	}
	key := "OWNER_OI"
	if direction == rowstore.TreeResourceOwnerOI {
		key = "REF_OI"
	}
	result := make([]ObjectRef, 0, len(rows))
	for _, row := range rows {
		oi := parseInt(row.Text(key))
		if oi == 0 {
			continue
		}
		ref, err := s.lookupObjectRef(ctx, relation.Kind, relation.TargetTable, fmt.Sprintf("%s_%d", relation.Role, parseInt(row.Text("SEQ_NUM"))), oi)
		if err != nil {
			return result, err
		}
		result = append(result, ref)
	}
	return result, nil
}

func (s Store) contentTreeResourceRefs(ctx context.Context, relations []contentTreeResourceRelation) ([]ObjectRef, error) {
	seenRefs := map[string]bool{}
	var result []ObjectRef
	for _, relation := range relations {
		refs, err := s.contentTreeResourceRelationRefs(ctx, relation)
		if err != nil {
			return result, err
		}
		for _, ref := range refs {
			key := relation.Kind + ":" + strconv.FormatInt(ref.OI, 10)
			if seenRefs[key] {
				continue
			}
			seenRefs[key] = true
			ref.Role = relation.Role
			result = append(result, ref)
		}
	}
	return result, nil
}

func (s Store) contentTreeResourceRelationRefs(ctx context.Context, relation contentTreeResourceRelation) ([]ObjectRef, error) {
	exists, err := s.tableExists(ctx, relation.RelationTable)
	if err != nil || !exists {
		return nil, err
	}
	scanKey := "relation|" + strings.ToUpper(relation.RelationTable) + "|" + strings.ToUpper(relation.TargetColumn)
	owners := s.contentTreeUnscannedOwners(scanKey, uniqueObjectVersions(relation.Owners))
	if len(owners) == 0 {
		return nil, nil
	}
	chunkSize := contentTreeChunkSize
	var result []ObjectRef
	for start := 0; start < len(owners); start += chunkSize {
		end := start + chunkSize
		if end > len(owners) {
			end = len(owners)
		}
		refs, err := s.contentTreeResourceRelationRefsChunk(ctx, relation, owners[start:end])
		if err != nil {
			return result, err
		}
		result = append(result, refs...)
	}
	s.markContentTreeOwnersScanned(scanKey, owners)
	return result, nil
}

func (s Store) contentTreeResourceRelationRefsChunk(ctx context.Context, relation contentTreeResourceRelation, owners []objectVersion) ([]ObjectRef, error) {
	if len(owners) == 0 {
		return nil, nil
	}
	targetColumn := relation.TargetColumn
	if targetColumn == "" {
		targetColumn = "REF_OI"
	}
	var pending []messageResourceRef
	var err error
	if strings.HasPrefix(relation.RelationTable, "LIBRARYRULE_X_") || strings.HasSuffix(relation.RelationTable, "_X_RULE") {
		pending, err = s.libraryRuleResourceRelationRows(ctx, relation.RelationTable, targetColumn, owners)
	} else if strings.HasPrefix(relation.RelationTable, "EFUNC_X_") || strings.HasSuffix(relation.RelationTable, "_X_FUNC") {
		pending, err = s.functionResourceRelationRows(ctx, relation.RelationTable, targetColumn, owners)
	} else if strings.HasPrefix(relation.RelationTable, "MESSAGE_X_") || strings.HasSuffix(relation.RelationTable, "_X_MESSAGE") {
		pending, err = s.messageResourceRelationRows(ctx, relation.RelationTable, targetColumn, owners, nil)
	} else {
		var rows []designmodel.TreeResourceRow
		rows, _, err = s.readModel.TreeResources(ctx, rowstore.TreeResourceRead{Table: relation.RelationTable, TargetColumn: targetColumn, Owners: treeResourceOwners(owners)})
		for _, row := range rows {
			if oi := parseInt(row.Text(targetColumn)); oi != 0 {
				pending = append(pending, messageResourceRef{seq: parseInt(row.Text("SEQ_NUM")), refOI: oi})
			}
		}
	}
	if err != nil {
		return nil, err
	}
	targetOIs := make([]int64, 0, len(pending))
	for _, item := range pending {
		targetOIs = append(targetOIs, item.refOI)
	}
	if err := s.prefetchObjectRefs(ctx, relation.Kind, relation.TargetTable, targetOIs); err != nil {
		return nil, err
	}

	result := make([]ObjectRef, 0, len(pending))
	for _, item := range pending {
		ref, err := s.lookupObjectRef(ctx, relation.Kind, relation.TargetTable, fmt.Sprintf("%s_%d", relation.Role, item.seq), item.refOI)
		if err != nil {
			return result, err
		}
		result = append(result, ref)
	}
	return result, nil
}

// objectVersionKey names one object version, so a batched read can hand its
// rows back to the owner that asked for them.
func objectVersionKey(oi, version int64) string {
	return strconv.FormatInt(oi, 10) + ":" + strconv.FormatInt(version, 10)
}

// sortObjectVersions orders a batch so the query it builds and the rows it
// returns do not depend on map iteration order.
func sortObjectVersions(values []objectVersion) {
	sort.Slice(values, func(i, j int) bool {
		if values[i].OI != values[j].OI {
			return values[i].OI < values[j].OI
		}
		return values[i].Version < values[j].Version
	})
}

func uniqueObjectVersions(values []objectVersion) []objectVersion {
	seen := map[string]bool{}
	var result []objectVersion
	for _, value := range values {
		if value.OI == 0 || value.Version == 0 {
			continue
		}
		key := strconv.FormatInt(value.OI, 10) + ":" + strconv.FormatInt(value.Version, 10)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, value)
	}
	return result
}

func uniqueObjectRefOIs(values []ObjectRef) []int64 {
	seen := map[int64]bool{}
	var result []int64
	for _, value := range values {
		if value.OI == 0 || seen[value.OI] {
			continue
		}
		seen[value.OI] = true
		result = append(result, value.OI)
	}
	return result
}

// treeResourceOwners preserves exact history and caller batch order.
func treeResourceOwners(owners []objectVersion) []rowstore.ComponentInventoryOwner {
	result := make([]rowstore.ComponentInventoryOwner, len(owners))
	for i, owner := range owners {
		result[i] = rowstore.ComponentInventoryOwner{OI: owner.OI, Version: owner.Version}
	}
	return result
}

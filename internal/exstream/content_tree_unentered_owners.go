package exstream

import (
	"context"
)

// contentTreeUnenteredOwnerRefs reads what a design object holds when the closure
// carries that object but the hierarchy never enters it.
//
// A MESSAGE object belongs to an application without being placed. Some pages,
// messages and page templates are reached only through reference columns, so the
// rule a row stores in its own RULE_OI and the rules and functions the lists of
// its components hold would never be read. Reading a component's rule-list pointer
// as the list it is turns a real object into a missing one.
//
// A MESSAGE row a document flows onto, and one a section names as its design
// page, is carried without being placed. Such a row stores the page template it
// is laid out on in PGTEMPLATE_OI, the paper type it prints on in PAPERTYPE_OI, the
// variable that picks that paper type in PAPERTYPE_VAR_OI and the barcodes it carries
// in its MESSAGE_X_BARCODE rows - the columns and the rows a placed page has read for
// it as message_page_template, message_paper_type, page_paper_type_variable and
// page_barcode. Reading them is what puts that template, and through the
// template-components pass below the components and library components it places,
// into the answer; the template is read here because those components have to be
// collected before the late-owner round, and the paper type, its variable and those
// barcodes are merged after that round by contentTreeUnenteredMessageMediaRefs, so an
// object a route that already ran named keeps the entry that route gave it.
//
// Both reads here are ones the answer already performs. The rule a MESSAGE row
// stores in its own RULE_OI comes from the resource-ref table, which reads that
// column for a placed page as its own rule and for a paragraph as paragraph_rule,
// and which resolves owners from the references its own earlier entries produced.
// What the components of these owners hold comes from the same batched component
// read a preview view uses, the library components those components draw on keep
// their own columns and lists through the read contentTreeLateOwnerRefs performs
// over the sets this read enlarges, and the references all of that collects are
// resolved by the pass that resolves every other reference in the answer.
func (s Store) contentTreeUnenteredOwnerRefs(ctx context.Context, result *ApplicationContentTree, uniqueRefs *contentTreeUniqueRefs, owners contentTreeResourceOwners, maxDepth int) error {
	if uniqueRefs == nil || result == nil {
		return nil
	}
	// What the unentered rows name in their own columns and barcode rows is read
	// first, so the template-components pass below covers the templates they name
	// and not only the ones the references had already resolved.
	if err := s.contentTreeUnenteredMessageOwnRefs(ctx, result, uniqueRefs, owners); err != nil {
		return err
	}
	// This collects what the components hold, in one call so the findings behind them
	// are prefetched in batches rather than once per owner.
	messages, templates := contentTreeUnreadComponentOwners(result, owners)
	refsOwners := make([]componentRefOwner, 0, len(messages)+len(templates))
	for _, owner := range messages {
		refsOwners = append(refsOwners, componentRefOwner{OI: owner.OI, Version: owner.Version, TN: "21"})
	}
	for _, owner := range templates {
		refsOwners = append(refsOwners, componentRefOwner{OI: owner.OI, Version: owner.Version, TN: "175"})
	}
	if len(refsOwners) == 0 {
		return nil
	}
	refsByOwner, err := s.componentRefsForOwnerVersions(ctx, refsOwners)
	if err != nil {
		return err
	}
	var refs []ComponentRef
	for index := range refsOwners {
		refs = append(refs, refsByOwner[index]...)
	}
	components, err := s.contentComponents(ctx, refs, 0, 0, maxDepth, map[string]bool{})
	if err != nil {
		return err
	}
	addContentComponentSummary(&result.Summary, uniqueRefs, components)
	// A walked page names its components' languages and named flows next to their
	// references; so does an owner read here.
	for _, component := range components {
		addComponentSupportRefs(uniqueRefs, component)
	}
	return nil
}

// A MESSAGE row the answer carries without entering keeps its page template in
// PGTEMPLATE_OI. That template's number joins the reference set and the published
// template list here, before the template-components pass below reads what it places
// and the late-owner round reads the library components those components draw on. A
// template that is already in the set keeps its place: the merge is by reference. The
// same rows' paper type, paper-type variable and barcodes are read by
// contentTreeUnenteredMessageMediaRefs after that round, which is where an object
// another route already published can keep its entry.
func (s Store) contentTreeUnenteredMessageOwnRefs(ctx context.Context, result *ApplicationContentTree, uniqueRefs *contentTreeUniqueRefs, owners contentTreeResourceOwners) error {
	unentered := contentTreeUnenteredMessageOwners(result, owners)
	if len(unentered) == 0 {
		return nil
	}
	templates, err := s.contentTreeColumnRefs(ctx, unentered, "MESSAGE", []contentTreeColumnRef{
		{Column: "PGTEMPLATE_OI", Kind: "page_template", TargetTable: "PAGETEMPLATE", Role: "message_page_template"},
	})
	if err != nil {
		return err
	}
	for _, ref := range templates {
		addIntRef(uniqueRefs, "page_template", ref.OI)
	}
	result.ReferencedPageTemplates = mergeObjectRefs(result.ReferencedPageTemplates, templates)
	return nil
}

// contentTreeUnenteredMessageMediaRefs reads, for the MESSAGE rows the answer carries
// without entering, the media those rows name: the paper type in PAPERTYPE_OI, the
// variable that selects it in PAPERTYPE_VAR_OI, and the barcodes in
// MESSAGE_X_BARCODE. These are the batched owner reads the resource-ref table already
// runs over MESSAGE owners for a placed page, applied to the rows this walk never
// placed.
//
// A queue message's paper type, the variable that selects it and its barcodes are
// design, not a run-time print setting: the compiled package writes each as its own
// object and names it as a use of that message, so a reference published on the
// placed-page route and skipped on this one reads as an object only one side holds.
//
// The merge runs after contentTreeLateOwnerRefs rather than beside the template read
// above because mergeObjectRefs keeps the first entry for an object, and an object a
// route that already ran named must keep the entry that route published.
//
// The roles are the ones the same column and the same relation carry elsewhere:
// message_paper_type is what the resource-ref table publishes for a placed page's
// PAPERTYPE_OI, and page_barcode names the MESSAGE_X_BARCODE relation whoever the owner
// is. The variable is the exception - a placed page publishes PAPERTYPE_VAR_OI as
// page_paper_type_variable and a paragraph as paragraph_paper_type_variable - because
// this row is a message rather than a page, so it is published as
// message_paper_type_variable.
//
// The cost is bounded by the owners this answer already carries: one chunked read per
// column set and one per relation, over the MESSAGE rows the traversal never placed,
// each of them skipped by the scan memo once read. Each read resolves the object it
// names through the header lookup the resolve pass would use, so nothing here depends
// on running early.
func (s Store) contentTreeUnenteredMessageMediaRefs(ctx context.Context, result *ApplicationContentTree, owners contentTreeResourceOwners) error {
	unentered := contentTreeUnenteredMessageOwners(result, owners)
	if len(unentered) == 0 {
		return nil
	}
	paperTypes, err := s.contentTreeColumnRefs(ctx, unentered, "MESSAGE", []contentTreeColumnRef{
		{Column: "PAPERTYPE_OI", Kind: "paper_type", TargetTable: "E_PAPERTYPE", Role: "message_paper_type"},
	})
	if err != nil {
		return err
	}
	paperTypeVariables, err := s.contentTreeColumnRefs(ctx, unentered, "MESSAGE", []contentTreeColumnRef{
		{Column: "PAPERTYPE_VAR_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "message_paper_type_variable"},
	})
	if err != nil {
		return err
	}
	barcodes, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
		storageResourceRelation(unentered, "page_barcode", "barcode", "page_barcode"),
	})
	if err != nil {
		return err
	}
	result.ReferencedPaperTypes = mergeObjectRefs(result.ReferencedPaperTypes, paperTypes)
	result.ReferencedVariables = mergeObjectRefs(result.ReferencedVariables, paperTypeVariables)
	result.ReferencedBarcodes = mergeObjectRefs(result.ReferencedBarcodes, barcodes)
	return nil
}

// contentTreeBarcodeOwnedRefs publishes what a barcode keeps in its own row and in the
// parts its string is built from, once every route that can name a barcode has merged it.
//
// FONT_OI and HRIFONT_OI sit beside the HRI geometry and digits barcode describe already
// publishes, and each E_BARCODE_SECTION part draws its digits from the variable REF_OI
// names; object where-used names a barcode through all three with these same columns and
// roles.
//
// The read runs last because a barcode joins the answer through six routes and the last
// of them is the carried-message read above. The same placement is what keeps an existing
// entry as the route that named it published it.
//
// A part's variable stands behind its own references the way every other named variable
// does, so it goes through the same closure. That closure runs over a reference set of
// this pass's own, holding nothing but the parts this read named, and only its additions
// merge back: expanding a part's variables cannot move an entry the walk already fixed,
// and the variables those part variables depend on still join the answer.
func (s Store) contentTreeBarcodeOwnedRefs(ctx context.Context, result *ApplicationContentTree, owners contentTreeResourceOwners) error {
	barcodes := objectRefsToObjectVersions(result.ReferencedBarcodes)
	if len(barcodes) == 0 {
		return nil
	}
	fonts, err := s.contentTreeColumnRefs(ctx, barcodes, "E_BARCODE", []contentTreeColumnRef{
		{Column: "FONT_OI", Kind: "font", TargetTable: "FONT", Role: "barcode_font"},
		{Column: "HRIFONT_OI", Kind: "font", TargetTable: "FONT", Role: "barcode_hri_font"},
	})
	if err != nil {
		return err
	}
	parts, err := s.contentTreeResourceRefs(ctx, []contentTreeResourceRelation{
		{Owners: barcodes, RelationTable: "E_BARCODE_SECTION", TargetColumn: "REF_OI", Kind: "variable", TargetTable: "E_VARIABLE", Role: "barcode_build_part_variable"},
	})
	if err != nil {
		return err
	}
	result.ReferencedFonts = mergeObjectRefs(result.ReferencedFonts, fonts)
	expanded := &ApplicationContentTree{ReferencedVariables: parts}
	if err := s.contentTreeDependencyClosure(ctx, expanded, owners); err != nil {
		return err
	}
	// These are the four families the dependency closure writes; a part's variable and
	// whatever it names join the answer, and an object another route published first keeps
	// the entry that route gave it.
	result.ReferencedVariables = mergeObjectRefs(result.ReferencedVariables, expanded.ReferencedVariables)
	result.ReferencedFunctions = mergeObjectRefs(result.ReferencedFunctions, expanded.ReferencedFunctions)
	result.ReferencedDataFiles = mergeObjectRefs(result.ReferencedDataFiles, expanded.ReferencedDataFiles)
	result.ReferencedRules = mergeObjectRefs(result.ReferencedRules, expanded.ReferencedRules)
	return nil
}

// contentTreeLateOwnerRefs reads, for the owners the unentered read reached, the
// relations the resource reads ran without them.
//
// A library component placed only on a page template keeps its rule, variable,
// style, font and search-key lists in the same rows a library component placed on
// a page does, and a design layer a page template's component names keeps its rule
// in DESIGN_LAYER.RULE_OI. Every pass that reads those runs before this one,
// because each reads the owner sets the hierarchy established: the library
// components a page template draws on are in none of them, since only the
// template's own components name them. The same lookups run here over the sets
// this read enlarged, so there is one route to these objects rather than a second
// one for this path - the walk's scan memo means an owner an earlier pass already
// covered is not read again.
func (s Store) contentTreeLateOwnerRefs(ctx context.Context, result *ApplicationContentTree) error {
	owners := contentTreeResourceOwners{
		Libraries:     objectRefsToObjectVersions(result.ReferencedLibraries),
		PageTemplates: objectRefsToObjectVersions(result.ReferencedPageTemplates),
		Templates:     objectRefsToObjectVersions(result.ReferencedTemplates),
	}
	if err := s.contentTreeLibraryComponentDirectRefs(ctx, result, owners.Libraries); err != nil {
		return err
	}
	if err := s.contentTreeDesignLayerRules(ctx, result); err != nil {
		return err
	}
	for _, lookups := range [][]contentTreeResourceRefLookup{
		contentTreeInitialResourceRefLookups,
		contentTreeSupportResourceRefLookups,
		contentTreeDesignLayerResourceRefLookups,
	} {
		if err := runContentTreeResourceRefLookups(s, ctx, result, owners, lookups); err != nil {
			return err
		}
	}
	return s.contentTreeDependencyClosure(ctx, result, owners)
}

// contentTreeUnenteredMessageOwners names the MESSAGE rows the answer carries that
// the traversal never placed. A placed page or paragraph had its own RULE_OI read
// under the placement that reached it, so re-reading it there would only repeat that
// work under another word. A preview view's target is not placed, so its rule column
// is read here even though its components were already summarised.
func contentTreeUnenteredMessageOwners(result *ApplicationContentTree, owners contentTreeResourceOwners) []objectVersion {
	placed := make(map[string]bool, len(owners.Pages)+len(owners.Paragraphs))
	for _, group := range [][]objectVersion{owners.Pages, owners.Paragraphs} {
		for _, owner := range group {
			placed[objectVersionKey(owner.OI, owner.Version)] = true
		}
	}
	seen := make(map[string]bool, len(result.ReferencedMessages))
	var unentered []objectVersion
	for _, ref := range result.ReferencedMessages {
		key := objectVersionKey(ref.OI, ref.Version)
		if ref.OI == 0 || ref.Version == 0 || placed[key] || seen[key] {
			continue
		}
		seen[key] = true
		unentered = append(unentered, objectVersion{OI: ref.OI, Version: ref.Version})
	}
	return unentered
}

// contentTreeUnreadComponentOwners names the MESSAGE rows and page templates whose
// components the answer never summarised. The page-template list it reads is the one
// contentTreeUnenteredMessageOwnRefs has already enlarged, so a template only an
// unentered page names is read here too. A placed page, a section paragraph and a
// preview view's target each already had their components read and counted, so
// reading one of them again would count every component twice. A page template
// stores no rule of its own, so what its components hold is all a template
// contributes, and a template no preview view opened is read here.
func contentTreeUnreadComponentOwners(result *ApplicationContentTree, owners contentTreeResourceOwners) ([]objectVersion, []objectVersion) {
	// Every owner whose components the answer already counted, kept per table because a
	// page template and a MESSAGE row can carry the same number. Placed pages and
	// section paragraphs are read as MESSAGE owners; a preview view reads the
	// components of its target, whether that target is a MESSAGE or a PAGETEMPLATE row.
	read := map[string]map[string]bool{"MESSAGE": {}, "PAGETEMPLATE": {}}
	for _, owner := range append(append([]objectVersion(nil), owners.Pages...), owners.Paragraphs...) {
		read["MESSAGE"][objectVersionKey(owner.OI, owner.Version)] = true
	}
	for _, view := range result.Views {
		if view.View.OI == 0 || view.View.Version == 0 {
			continue
		}
		table := "MESSAGE"
		if view.View.TargetTable == "PAGETEMPLATE" {
			table = "PAGETEMPLATE"
		}
		read[table][objectVersionKey(view.View.OI, view.View.Version)] = true
	}
	unread := func(table string, refs []ObjectRef) []objectVersion {
		seen := make(map[string]bool, len(refs))
		var out []objectVersion
		for _, ref := range refs {
			key := objectVersionKey(ref.OI, ref.Version)
			if ref.OI == 0 || ref.Version == 0 || read[table][key] || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, objectVersion{OI: ref.OI, Version: ref.Version})
		}
		return out
	}
	return unread("MESSAGE", result.ReferencedMessages), unread("PAGETEMPLATE", result.ReferencedPageTemplates)
}

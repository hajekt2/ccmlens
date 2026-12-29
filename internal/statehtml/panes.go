package statehtml

import (
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/reviewhtml"
)

// One pane per object, plus the overview the page opens on.
//
// The pane is the object as the contract carries it, in the contract's own
// order of concerns: who it is, where it sits, what the source states about it,
// what it maps, what it computes, what it says. Every optional member renders
// only when present, and what the producer declared unavailable is listed at
// the end of the pane by its declaration - absent and undeclared means the
// object genuinely has none, so nothing is rendered there, exactly as the
// contract reads.

// --- overview ---------------------------------------------------------------

// writeOverview is the pane the page opens on: the inventory, the data files,
// and what this document does not carry. The last section leads with the
// document-level declarations because they are the honest boundary of every
// claim the page makes, and a page that hid them would be claiming more than
// the tool does.
func (p *page) writeOverview() {
	state := p.state
	p.Raw("<section class=\"pane overview\" id=\"overview\">\n")

	placementsByType := map[string]int{}
	anonymous := 0
	placed := 0
	for index := range state.Nodes {
		if _, ok := p.paneFor(state.Nodes[index].Identity); ok {
			placementsByType[state.Nodes[index].Identity.ObjectType]++
			placed++
			continue
		}
		anonymous++
	}
	p.Raw("<h2>Inventory</h2>\n")
	// The placement count is a hierarchy answer. A package proves membership
	// and not containment, so its document places nothing, and the column would
	// stand empty down the whole table - which reads as a failed extraction
	// rather than as the coverage the header already states.
	p.Raw("<table>\n<thead><tr><th>Object type</th><th>Objects</th>")
	if placed > 0 {
		p.Raw("<th>Placements</th>")
	}
	p.Raw("</tr></thead>\n<tbody>\n")
	for _, entry := range p.typeCounts() {
		cells := []string{entry.Value, strconv.Itoa(entry.Count)}
		if placed > 0 {
			placements := ""
			if count := placementsByType[entry.Value]; count > 0 {
				placements = strconv.Itoa(count)
			}
			cells = append(cells, placements)
		}
		p.WriteRow(cells)
	}
	p.Raw("</tbody>\n</table>\n")
	if anonymous > 0 {
		p.Raw("<p class=\"meta\">The hierarchy additionally carries " +
			p.Esc(reviewhtml.Pluralize(anonymous, "anonymous drawing object", "anonymous drawing objects")) +
			" - the blocks and cells inside pages - folded under their parents in the tree.</p>\n")
	}

	p.writeOverviewDataFiles()
	p.writeOverviewAvailability()
	p.Raw("</section>\n")
}

// writeOverviewDataFiles is the one inventory a reader of a whole application
// asks about by name: what feeds it. Each row links to the pane that holds the
// mapping table.
func (p *page) writeOverviewDataFiles() {
	type row struct {
		object *designstate.Object
	}
	var rows []row
	for index := range p.state.Objects {
		if p.state.Objects[index].DataFile != nil {
			rows = append(rows, row{object: &p.state.Objects[index]})
		}
	}
	if len(rows) == 0 {
		return
	}
	p.Raw("<h2>Data files</h2>\n")
	p.Raw("<table>\n<thead><tr><th>Data file</th><th>File type</th><th>Format</th><th>Mappings</th></tr></thead>\n<tbody>\n")
	for _, entry := range rows {
		identity := entry.object.Identity
		name := "<td>" + p.refText(designstate.Ref{ObjectType: identity.ObjectType, Name: identity.Name, OI: identity.OI}) + "</td>"
		p.Raw("<tr>" + name +
			"<td>" + p.Esc(entry.object.DataFile.FileType) + "</td>" +
			"<td>" + p.Esc(entry.object.DataFile.Format) + "</td>" +
			"<td>" + strconv.Itoa(len(entry.object.DataFile.Mappings)) + "</td></tr>\n")
	}
	p.Raw("</tbody>\n</table>\n")
}

// writeOverviewAvailability states the document's boundary: the paths the
// producer declared it could not fill, document-wide first and then the
// per-object declarations aggregated to a count, because five hundred
// identical reasons are one fact.
func (p *page) writeOverviewAvailability() {
	p.Raw("<h2>What this document does not carry</h2>\n")
	perObject := map[string]int{}
	for _, object := range p.state.Objects {
		for _, entry := range object.Availability {
			if entry.State != designstate.Available {
				perObject[entry.Path+" ("+string(entry.State)+")"]++
			}
		}
	}
	if len(p.state.Availability) == 0 && len(p.state.ObjectTypeAvailability) == 0 && len(perObject) == 0 {
		p.Raw("<p>Nothing declared: every contract path this document defines is filled, and an absent value on this page is a real emptiness.</p>\n")
		return
	}
	p.Raw("<p class=\"meta\">A path listed here could not be produced from this source, for the stated reason. " +
		"A path not listed is real: a value there is a fact, and no value there is a real emptiness.")
	if len(p.state.ObjectTypeAvailability) > 0 {
		// Added only where a class list follows, so a document that declares no
		// class renders exactly as it did before that list existed.
		p.Raw(" A class listed here has no object in this source at all.")
	}
	p.Raw("</p>\n")
	if len(p.state.Availability) > 0 {
		p.Raw("<ul class=\"availability\">\n")
		for _, entry := range p.state.Availability {
			p.Raw("<li><code>" + p.Esc(entry.Path) + "</code> <span class=\"state\">" + p.Esc(string(entry.State)) + "</span>")
			if entry.Reason != "" {
				p.Raw(" <span class=\"why\">" + p.Esc(entry.Reason) + "</span>")
			}
			p.Raw("</li>\n")
		}
		p.Raw("</ul>\n")
	}
	p.writeObjectTypeAvailability()
	if len(perObject) > 0 {
		p.Raw("<details class=\"availability-objects\"><summary>Declared per object (" +
			strconv.Itoa(len(perObject)) + " paths)</summary>\n<ul class=\"availability\">\n")
		for _, key := range sortedKeys(perObject) {
			p.Raw("<li><code>" + p.Esc(key) + "</code> <span class=\"why\">on " +
				p.Esc(reviewhtml.Pluralize(perObject[key], "object", "objects")) + "</span></li>\n")
		}
		p.Raw("</ul>\n</details>\n")
	}
}

// writeObjectTypeAvailability states the object classes a source cannot carry.
// It is the same kind of boundary one level up, and it is the one a reader of a
// package page would otherwise have to infer from an inventory that simply has
// no such objects.
func (p *page) writeObjectTypeAvailability() {
	if len(p.state.ObjectTypeAvailability) == 0 {
		return
	}
	p.Raw("<ul class=\"availability\">\n")
	for _, entry := range p.state.ObjectTypeAvailability {
		p.Raw("<li><code>" + p.Esc(entry.ObjectType) +
			"</code> <span class=\"state\">" + p.Esc(string(entry.State)) +
			"</span> <span class=\"why\">no object of this class exists in this source")
		if entry.Reason != "" {
			p.Raw(": " + p.Esc(entry.Reason))
		}
		p.Raw("</span></li>\n")
	}
	p.Raw("</ul>\n")
}

// --- object panes -------------------------------------------------------------

// writeObjectPanes writes one pane per object, in objects[] order, under the
// ids newPage already assigned, so every tree row and cross-reference lands.
func (p *page) writeObjectPanes() {
	for index := range p.state.Objects {
		p.writeObjectPane(&p.state.Objects[index], "o"+strconv.Itoa(index+1))
	}
}

func (p *page) writeObjectPane(object *designstate.Object, id string) {
	identity := object.Identity
	p.Raw("<section class=\"pane object\" id=\"" + id + "\" data-class=\"" + p.Esc(identity.ObjectType) + "\">\n")
	if crumb := p.crumbFor(identity); len(crumb) > 0 {
		p.Raw("<p class=\"crumbs\">" + p.Crumb(crumb) + "</p>\n")
	}
	p.Raw("<h2><span class=\"type\">" + p.Esc(identity.ObjectType) + "</span> <code>" + p.Esc(displayName(identity)) + "</code></h2>\n")

	var facts []string
	if identity.OI != 0 {
		facts = append(facts, "oi "+strconv.FormatInt(identity.OI, 10))
	}
	if identity.Version != 0 {
		facts = append(facts, "version "+designstate.FormatVersion(identity.Version))
	}
	if object.LastEdit != "" {
		facts = append(facts, "last edited "+p.Esc(object.LastEdit))
	}
	if object.Owner != nil {
		facts = append(facts, "owned by "+p.refText(*object.Owner))
	}
	if len(facts) > 0 {
		p.Raw("<p class=\"facts\">" + strings.Join(facts, "; ") + ".</p>\n")
	}

	p.writePanePlacements(identity)
	p.writeDrawingStructure(identity)
	p.writeContents(identity)
	p.writePaneProperties(object.Properties)
	p.writePaneContains(object.Contains)
	if object.VariableSettings != nil {
		p.writeVariableSettings(object.VariableSettings)
	}
	if object.DataFile != nil {
		p.writeDataFile(object.DataFile)
	}
	if object.Code != nil {
		p.writeCode(object.Code)
	}
	p.writeWording("text", object.Text)
	p.writeWording("composed_text", object.ComposedText)
	p.writePaneAvailability(object.Availability)
	p.Raw("</section>\n")
}

// writePanePlacements is where the object sits: the first placement as the
// breadcrumb, every placement folded beneath it with the position's own
// properties, because a page placed twice has a size and an orientation per
// placement and not per page.
func (p *page) writePanePlacements(identity designstate.Identity) {
	indices := p.placements[objectKey(identity)]
	if len(indices) == 0 {
		return
	}
	first := p.state.Nodes[indices[0]]
	crumb := make([]string, 0, len(first.Path))
	for _, element := range first.Path[:max(len(first.Path)-1, 0)] {
		crumb = append(crumb, element.ObjectType+" "+element.Name)
	}
	if len(crumb) > 0 {
		p.Raw("<p class=\"placement\">Placed in " + p.Esc(strings.Join(crumb, " > ")))
		if len(indices) > 1 {
			p.Raw(" (+" + p.Esc(reviewhtml.Pluralize(len(indices)-1, "more placement", "more placements")) + ")")
		}
		p.Raw(".</p>\n")
	}
	if len(indices) > 1 || len(first.Properties) > 0 {
		p.Raw("<details class=\"placements\"><summary>All placements (" + strconv.Itoa(len(indices)) + ")</summary>\n<ul>\n")
		for _, index := range indices {
			node := p.state.Nodes[index]
			parts := make([]string, 0, len(node.Path))
			for _, element := range node.Path {
				parts = append(parts, element.ObjectType+" "+element.Name)
			}
			p.Raw("<li>" + p.Esc(strings.Join(parts, " > ")))
			if len(node.Properties) > 0 {
				p.Raw(" <span class=\"props\">" + p.Esc(propertiesInline(node.Properties)) + "</span>")
			}
			p.Raw("</li>\n")
		}
		p.Raw("</ul>\n</details>\n")
	}
}

// crumbFor is where an object sits, as the breadcrumb at the top of its pane:
// the ancestors of its first placement, each linked to its own pane, or - for
// an object no node places - the branch the tree shows it under.
func (p *page) crumbFor(identity designstate.Identity) []reviewhtml.CrumbPart {
	if indices := p.placements[objectKey(identity)]; len(indices) > 0 {
		path := p.state.Nodes[indices[0]].Path
		parts := make([]reviewhtml.CrumbPart, 0, len(path))
		for _, element := range path[:max(len(path)-1, 0)] {
			ancestor := designstate.Identity{ObjectType: element.ObjectType, Name: element.Name, OI: element.OI}
			part := reviewhtml.CrumbPart{Text: displayName(ancestor), Title: element.ObjectType + " " + displayName(ancestor)}
			if id, ok := p.paneFor(ancestor); ok {
				part.Href = id
			}
			parts = append(parts, part)
		}
		return parts
	}
	objectType := reviewhtml.CrumbPart{Text: identity.ObjectType}
	switch p.arrangement.kind {
	case arrangedAsResources:
		root := p.arrangement.root.node.Identity
		part := reviewhtml.CrumbPart{Text: displayName(root), Title: root.ObjectType + " " + displayName(root)}
		if id, ok := p.paneFor(root); ok {
			part.Href = id
		}
		// No hover on Resources here: a large variable pane list would carry the
		// same sentence the tree's own Resources row already states.
		return []reviewhtml.CrumbPart{part, {Text: "Resources", Muted: true}, objectType}
	case arrangedUnderSubject:
		if objectKey(identity) == objectKey(p.state.Subject) {
			return nil
		}
		subject := p.state.Subject
		return []reviewhtml.CrumbPart{{Text: displayName(subject), Title: subject.ObjectType + " " + displayName(subject),
			Href: p.arrangement.subjectPane}, objectType}
	}
	if len(p.roots) > 0 {
		return []reviewhtml.CrumbPart{{Text: "Not placed in the hierarchy", Muted: true}, objectType}
	}
	return []reviewhtml.CrumbPart{objectType}
}

// writeDrawingStructure states the anonymous drawing objects under the
// object's first placement, which the tree folds away or, for a lone one,
// omits: the blocks and cells are how deep the extraction reached, and a pane
// that dropped them would describe less than the document carries.
func (p *page) writeDrawingStructure(identity designstate.Identity) {
	indices := p.placements[objectKey(identity)]
	if len(indices) == 0 {
		return
	}
	_, anonymous := splitChildren(p.treeAt[indices[0]].children, p)
	if len(anonymous) == 0 {
		return
	}
	const listed = 5
	labels := make([]string, 0, listed)
	total := 0
	var count func(node *treeNode)
	count = func(node *treeNode) {
		total++
		for _, child := range node.children {
			count(child)
		}
	}
	for index, child := range anonymous {
		count(child)
		if index < listed {
			label := child.node.Identity.ObjectType + " " + displayName(child.node.Identity)
			if kind := propertyValue(child.node.Properties, "component_kind"); kind != "" {
				label += " (" + kind + ")"
			}
			labels = append(labels, label)
		}
	}
	text := "Drawing structure: " + reviewhtml.Pluralize(len(anonymous), "drawing object", "drawing objects")
	if total > len(anonymous) {
		text += " (" + strconv.Itoa(total) + " with their own parts)"
	}
	text += " - " + strings.Join(labels, ", ")
	if rest := len(anonymous) - len(labels); rest > 0 {
		text += ", and " + strconv.Itoa(rest) + " more"
	}
	p.Raw("<p class=\"meta drawing\">" + p.Esc(text) + ".</p>\n")
}

// contentsTypes are the containers whose pane carries the reading view.
var contentsTypes = map[string]bool{"document": true, "page": true, "section": true}

// writeContents is the reading view of a document, page, or section: its
// placed descendants in document order, each a link to its own pane, with a
// paragraph's decoded wording rendered beneath its heading, so the letter
// reads top to bottom in one place. It follows the object's first placement,
// the same one the breadcrumb states. Drawing structure between the levels is
// walked through rather than shown, because it carries no wording a reader
// reads.
func (p *page) writeContents(identity designstate.Identity) {
	if !contentsTypes[identity.ObjectType] {
		return
	}
	indices := p.placements[objectKey(identity)]
	if len(indices) == 0 {
		return
	}
	var body strings.Builder
	entries := 0
	var walk func(children []*treeNode, depth int)
	walk = func(children []*treeNode, depth int) {
		for _, child := range children {
			id, ok := p.paneFor(child.node.Identity)
			if !ok {
				walk(child.children, depth)
				continue
			}
			entries++
			child := child
			childIdentity := child.node.Identity
			body.WriteString("<div class=\"ct d" + strconv.Itoa(min(depth, 6)) + "\"><a class=\"ct-head\" href=\"#" + id + "\">" +
				"<span class=\"type\">" + p.Esc(childIdentity.ObjectType) + "</span> " + p.Esc(displayName(childIdentity)) + "</a>\n")
			if object := p.objects[objectKey(childIdentity)]; object != nil {
				boxes := object.Text
				if len(boxes) == 0 {
					boxes = object.ComposedText
				}
				for _, box := range boxes {
					if len(box.Runs) == 0 {
						continue
					}
					body.WriteString("<p class=\"flow\">")
					for _, run := range box.Runs {
						body.WriteString(p.runHTML(run))
					}
					body.WriteString("</p>\n")
				}
			}
			body.WriteString("</div>\n")
			walk(child.children, depth+1)
		}
	}
	walk(p.treeAt[indices[0]].children, 0)
	if entries == 0 {
		return
	}
	p.Raw("<h3>Contents</h3>\n<div class=\"contents\">\n" + body.String() + "</div>\n")
}

func (p *page) writePaneProperties(properties []designstate.Property) {
	if len(properties) == 0 {
		return
	}
	p.Raw("<h3>Properties</h3>\n<table class=\"kv\">\n<tbody>\n")
	for _, property := range properties {
		p.WriteRow([]string{property.Name, property.Value})
	}
	p.Raw("</tbody>\n</table>\n")
}

// writePaneContains is the object's own ordered children, linked, for a source
// that proves child order without a hierarchy.
func (p *page) writePaneContains(contains []designstate.Containment) {
	if len(contains) == 0 {
		return
	}
	p.Raw("<h3>Contains</h3>\n<ol class=\"contains\">\n")
	for _, entry := range contains {
		p.Raw("<li>" + p.refText(entry.Ref) + "</li>\n")
	}
	p.Raw("</ol>\n")
}

// writeDataFile is the mapping the file feeds the application through. The
// rows fold when the table is long - a data file may map many fields - and the
// count in the summary is the number a reader wanted first anyway.
func (p *page) writeDataFile(dataFile *designstate.DataFile) {
	p.Raw("<h3>Data file</h3>\n")
	var facts []string
	for _, fact := range []struct{ name, value string }{
		{"file type", dataFile.FileType}, {"format", dataFile.Format}, {"datasource", dataFile.Datasource},
		{"source path", dataFile.SourcePath}, {"datamap path", dataFile.DatamapPath}, {"root path", dataFile.RootPath},
		{"encoding", dataFile.Encoding}, {"delimiter", dataFile.Delimiter},
	} {
		if fact.value != "" {
			facts = append(facts, fact.name+" "+fact.value)
		}
	}
	if len(facts) > 0 {
		p.Raw("<p class=\"facts\">" + p.Esc(strings.Join(facts, "; ")) + ".</p>\n")
	}
	if len(dataFile.Mappings) == 0 {
		return
	}
	open := ""
	if len(dataFile.Mappings) <= 12 {
		open = " open"
	}
	positions := statedPositions(dataFile.Mappings)
	p.Raw("<details class=\"mappings\"" + open + "><summary>Mappings (" + strconv.Itoa(len(dataFile.Mappings)) + ")</summary>\n")
	p.Raw("<table>\n<thead><tr><th>Path</th><th>Variable</th>")
	for _, column := range positions {
		p.Raw("<th>" + p.Esc(column.heading) + "</th>")
	}
	p.Raw("</tr></thead>\n<tbody>\n")
	for _, mapping := range dataFile.Mappings {
		variable := ""
		if mapping.Variable != nil {
			variable = p.refText(*mapping.Variable)
		}
		path := mapping.Path
		if mapping.Attribute != "" {
			path += "/@" + mapping.Attribute
		}
		p.Raw("<tr><td>" + p.Esc(path) + "</td><td>" + variable + "</td>")
		for _, column := range positions {
			p.Raw("<td>" + p.Esc(optionalInt(column.of(mapping))) + "</td>")
		}
		p.Raw("</tr>\n")
	}
	p.Raw("</tbody>\n</table>\n</details>\n")
}

// positionColumn is one of the three members that place a mapping inside a
// record: the layout it belongs to and the offset and width it occupies there.
type positionColumn struct {
	heading string
	of      func(designstate.DataFileMapping) *int64
}

var positionColumns = []positionColumn{
	{"Layout", func(mapping designstate.DataFileMapping) *int64 { return mapping.Layout }},
	{"Begin", func(mapping designstate.DataFileMapping) *int64 { return mapping.Begin }},
	{"Length", func(mapping designstate.DataFileMapping) *int64 { return mapping.Length }},
}

// statedPositions is the position columns this file's own mappings fill.
//
// A position is a question only some data files answer. An XML or JSON mapping
// is addressed by its path and has no layout, offset, or width at all, and a
// delimited record has a layout but no column - so a table that always drew
// all three would print two or three empty columns for most real data files,
// and an empty column reads as data the tool failed to extract rather than as
// a question the format does not ask. Dropping a column hides nothing the page
// owes the reader: where the producer could not fill a position it declares
// the path, and the pane's own "not carried" list states that declaration
// whether or not a column is drawn.
func statedPositions(mappings []designstate.DataFileMapping) []positionColumn {
	stated := make([]positionColumn, 0, len(positionColumns))
	for _, column := range positionColumns {
		for _, mapping := range mappings {
			if column.of(mapping) != nil {
				stated = append(stated, column)
				break
			}
		}
	}
	return stated
}

// writeCode is the object's logic body, whole, in the same block the diff page
// renders a body in. The origin is stated beside it because a reconstructed
// body and an authored one read alike and must not be quoted alike.
func (p *page) writeCode(code *designstate.Code) {
	summary := "origin " + code.Origin
	if len(code.Arguments) > 0 {
		summary += " · arguments (" + strings.Join(code.Arguments, ", ") + ")"
	}
	p.Raw("<div class=\"change\"><div class=\"change-head\"><code class=\"field\">code</code> " +
		"<span class=\"change-summary\">" + p.Esc(summary) + "</span></div>\n")
	p.Raw("<pre class=\"lines numbered\">")
	for _, line := range strings.Split(code.Text, "\n") {
		p.Raw("<span class=\"ln\">" + p.Esc(line) + "</span>")
	}
	p.Raw("</pre></div>\n")
}

// writePaneAvailability is the object's own declarations, folded: they are the
// footnotes of the pane, and the overview already carries the totals.
//
// An explicitly available path is one of those declarations and is rendered
// with the rest. It is how the contract narrows a broader one - a run whose
// font row did not resolve declares font not-decoded and font.ref available,
// because the reference is read even though the row behind it is not - so
// dropping it would leave the parent standing alone and say the reference is
// unread, which is the opposite of what the document states. The contract's
// own ordering is by path, so an override renders directly under the
// declaration it narrows.
func (p *page) writePaneAvailability(entries []designstate.FieldAvailability) {
	declared, overrides := 0, 0
	for _, entry := range entries {
		if entry.State == designstate.Available {
			overrides++
			continue
		}
		declared++
	}
	if declared == 0 && overrides == 0 {
		return
	}
	summary := "Not carried by this document (" + strconv.Itoa(declared) + ")"
	if declared == 0 {
		// Only overrides: the object is taking paths back out of a declaration
		// made at document scope, and that is what the fold is about here.
		summary = "Carried despite a broader declaration (" + strconv.Itoa(overrides) + ")"
	}
	p.Raw("<details class=\"not-carried\"><summary>" + summary + "</summary>\n<ul class=\"availability\">\n")
	for _, entry := range entries {
		state := "<span class=\"state\">"
		if entry.State == designstate.Available {
			state = "<span class=\"state available\">"
		}
		p.Raw("<li><code>" + p.Esc(entry.Path) + "</code> " + state + p.Esc(string(entry.State)) + "</span>")
		if entry.Reason != "" {
			p.Raw(" <span class=\"why\">" + p.Esc(entry.Reason) + "</span>")
		}
		p.Raw("</li>\n")
	}
	p.Raw("</ul>\n</details>\n")
}

func optionalInt(value *int64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatInt(*value, 10)
}

// Package statehtml renders one design-state document as a self-contained HTML
// description page: the whole application as one file a reader opens in a
// browser, with the design hierarchy as a tree on the left and the selected
// object on the right - its properties, settings, code, and wording -
// searchable, collapsible, and fetched from nowhere.
//
// It is a rendering of designstate.DesignState and of nothing else. Both CLIs
// produce that document - the design CLI from a repository, the package CLI
// from a compiled .pub - so one renderer serves both sources by construction,
// and the page inherits the contract's guarantees instead of restating them:
// the ordering is Normalize's, identity is the contract's identity, and what a
// build could not fill arrives as availability declarations and is shown as
// such rather than blending into real emptiness. A page that quietly omitted an
// undecoded field would claim the design has none, which is the misreading the
// contract exists to prevent.
//
// The page shell - builder, base style, tree script - is internal/reviewhtml,
// shared with the diff review page, so the two review pages this tool renders
// look and behave alike. Everything this page adds is what a description
// needs and a diff does not: the full hierarchy with its drawing structure, a
// pane per object, wording rendered as readable flowing text with variable
// references linked to the variables they name, and the settings and mapping
// tables.
//
// The same two properties hold as on the diff page. Every string that reaches
// the page is design data and goes through one escape, so a name cannot become
// markup. And the page degrades: without script the panes stack in document
// order over a native <details> tree, so the file prints, greps, and reads as
// a linear report.
package statehtml

import (
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/reviewhtml"
)

// FormatHTML renders a whole design state as a self-contained HTML page.
func FormatHTML(state designstate.DesignState) string {
	page := newPage(&state)
	page.Open(pageTitle(state), stateStyle)
	page.writeHeader()
	page.Raw("<div class=\"layout\">\n")
	page.writeTree()
	page.Raw("<main class=\"detail\" id=\"detail\">\n<div class=\"detail-inner panes\">\n")
	page.writeOverview()
	page.writeObjectPanes()
	page.Raw("</div>\n</main>\n</div>\n")
	page.Close()
	return page.String()
}

// pageTitle names the tab: the subject and which of the two sources described
// it, which is what a reader with the repository's page and the package's page
// open side by side tells them apart by.
func pageTitle(state designstate.DesignState) string {
	subject := displayName(state.Subject)
	return "Exstream design state: " + subject + " (" + string(state.Source.Type) + ")"
}

// page is the shared builder plus everything this page resolves up front: the
// pane id of every object, and the nodes that place it. Both maps are keyed by
// identity - OI first, name as the fallback the contract names for sources
// that cannot produce one - so a tree row, a contains reference, and a
// variable run in wording all reach the same pane the same way.
type page struct {
	reviewhtml.Page
	state *designstate.DesignState
	// paneID maps an object key to its pane id, assigned in objects[] order,
	// which Normalize made deterministic, so the same document renders the
	// same ids and a stored link keeps pointing at the same object.
	paneID map[string]string
	// placements maps an object key to the indices of the nodes that place it,
	// in node order, so a pane can state where its object sits without a walk.
	placements map[string][]int
	// objects maps an object key to the object, for the reading view, which
	// renders a placed paragraph's wording under its section.
	objects map[string]*designstate.Object
	// roots is the rebuilt hierarchy, and treeAt the tree position of each
	// node by its index, so a pane reaches its first placement's children.
	roots  []*treeNode
	treeAt []*treeNode
	// arrangement is where the objects no node places hang in the tree.
	arrangement arrangement
}

func newPage(state *designstate.DesignState) *page {
	p := &page{
		state:      state,
		paneID:     make(map[string]string, len(state.Objects)),
		placements: make(map[string][]int),
		objects:    make(map[string]*designstate.Object, len(state.Objects)),
	}
	for index := range state.Objects {
		key := objectKey(state.Objects[index].Identity)
		p.paneID[key] = "o" + strconv.Itoa(index+1)
		p.objects[key] = &state.Objects[index]
	}
	for index := range state.Nodes {
		key := objectKey(state.Nodes[index].Identity)
		if _, ok := p.paneID[key]; ok {
			p.placements[key] = append(p.placements[key], index)
		}
	}
	p.roots, p.treeAt = buildTree(state.Nodes)
	p.arrangement = p.arrange()
	return p
}

// objectKey pairs a node with its object the way the contract pairs documents:
// by OI where the source produced one, by type and name where it could not.
func objectKey(identity designstate.Identity) string {
	if identity.OI != 0 {
		return identity.ObjectType + "\x00#" + strconv.FormatInt(identity.OI, 10)
	}
	return identity.ObjectType + "\x00" + identity.Name
}

// paneFor returns the pane id an identity resolves to, and whether it resolves
// at all. A node that resolves is a design object with a pane; one that does
// not is anonymous drawing structure and gets a row without a link.
func (p *page) paneFor(identity designstate.Identity) (string, bool) {
	id, ok := p.paneID[objectKey(identity)]
	return id, ok
}

// displayName is what a row or heading calls an object. Rules and other
// unnamed objects are real and must still be tellable apart, so an empty name
// falls back to the OI rather than to a blank the eye cannot select.
func displayName(identity designstate.Identity) string {
	if identity.Name != "" {
		return identity.Name
	}
	if identity.OI != 0 {
		return "oi " + strconv.FormatInt(identity.OI, 10)
	}
	return "(unnamed)"
}

// --- header ---------------------------------------------------------------

// writeHeader is the envelope as a reader should meet it: what is described,
// which source described it, and how far the document was taken. The source
// type is the badge because it is the one word that frames every claim on the
// page, and the depth is the pill because it says what the document can and
// cannot contain, so a standard-depth page without wording is read as shallow
// rather than as empty. The long lines - the source with its digest, what the
// depth and the coverage mean, the tool - sit under Details.
func (p *page) writeHeader() {
	state := p.state
	var details strings.Builder
	details.WriteString("<dl>\n")
	details.WriteString("<dt>subject</dt><dd><span class=\"type\">" + p.Esc(state.Subject.ObjectType) + "</span> <strong>" +
		p.Esc(displayName(state.Subject)) + "</strong>")
	if state.Subject.Version != 0 {
		details.WriteString(" <span class=\"muted\">version " + p.Esc(designstate.FormatVersion(state.Subject.Version)) + "</span>")
	}
	if state.Subject.OI != 0 {
		details.WriteString(" <span class=\"muted\">oi " + strconv.FormatInt(state.Subject.OI, 10) + "</span>")
	}
	details.WriteString("</dd>\n")
	details.WriteString("<dt>source</dt><dd>" + p.sourceLine() + "</dd>\n")
	details.WriteString("<dt>depth</dt><dd>" + p.Esc(string(state.Depth)) + " - " + p.Esc(depthMeaning(state.Depth)) + "</dd>\n")
	details.WriteString("<dt>coverage</dt><dd>" + p.Esc(string(state.Coverage)) + " - " + p.Esc(coverageMeaning(state.Coverage)) + "</dd>\n")
	details.WriteString("<dt>tool</dt><dd>" + p.Esc(buildinfo.ProductName) + " " + p.Esc(state.ToolVersion) +
		", design-state schema " + strconv.Itoa(state.SchemaVersion) + "</dd>\n")
	details.WriteString("</dl>\n")
	details.WriteString("<p class=\"headline\">" + p.Esc(p.headline()) + "</p>\n")

	subject := displayName(state.Subject)
	if state.Subject.Version != 0 {
		subject += " " + designstate.FormatVersion(state.Subject.Version)
	}
	p.WriteHeader(reviewhtml.Header{
		Title:       "Design state",
		SubjectType: state.Subject.ObjectType,
		Subject:     subject,
		Badge:       string(state.Source.Type),
		BadgeTitle:  p.sourceTitle(),
		Pill:        string(state.Depth) + " depth",
		PillClass:   "depth depth-" + string(state.Depth),
		Chips:       p.typeCounts(),
		ChipsLabel:  "Object types",
		Details:     details.String(),
	})
}

// sourceTitle is the badge's hover: the source in one plain line.
func (p *page) sourceTitle() string {
	source := p.state.Source
	if source.Type == designstate.SourcePackage {
		return string(source.Type) + " " + source.File
	}
	title := "repository profile " + source.Profile
	if source.Mode != "" {
		title += ", mode " + source.Mode
	}
	return title
}

// sourceLine renders the source the way its own members describe it, digest
// included: the page outlives the run that wrote it, and the digest is what
// ties it back to the exact package bytes it describes.
func (p *page) sourceLine() string {
	source := p.state.Source
	if source.Type == designstate.SourcePackage {
		line := "<code>" + p.Esc(source.File) + "</code>"
		if generation := source.FormatGeneration; generation != nil {
			line += " <span class=\"muted\">generation " + p.Esc(generation.Label) + " (" + p.Esc(generation.Support) + ")</span>"
		}
		if source.SHA256 != "" {
			line += " <span class=\"muted\">sha256 <code>" + p.Esc(source.SHA256) + "</code></span>"
		}
		return line
	}
	line := "profile <code>" + p.Esc(source.Profile) + "</code>"
	if source.Mode != "" {
		line += " <span class=\"muted\">mode " + p.Esc(source.Mode) + "</span>"
	}
	if source.Dialect != "" {
		line += " <span class=\"muted\">dialect " + p.Esc(source.Dialect) + "</span>"
	}
	return line
}

func depthMeaning(depth designstate.Depth) string {
	if depth.Detailed() {
		return "includes code bodies and decoded wording"
	}
	return "identity, structure, and settings; code bodies and wording exist at detailed depth only"
}

func coverageMeaning(coverage designstate.Coverage) string {
	switch coverage {
	case designstate.CoverageBoth:
		return "the source proves both the ordered hierarchy and the flat inventory"
	case designstate.CoverageHierarchy:
		return "the source proves the ordered hierarchy"
	default:
		return "the source proves membership, not containment; an empty hierarchy is not a claim about the design"
	}
}

// headline is the one sentence a reader takes away, in the numbers the
// document actually carries.
func (p *page) headline() string {
	state := p.state
	sentence := state.Subject.ObjectType + " " + displayName(state.Subject)
	if state.Subject.Version != 0 {
		sentence += " version " + designstate.FormatVersion(state.Subject.Version)
	}
	sentence += ": " + reviewhtml.Pluralize(len(state.Objects), "object", "objects")
	if len(state.Nodes) > 0 {
		sentence += " and " + reviewhtml.Pluralize(len(state.Nodes), "placement", "placements")
	}
	if state.Source.Type == designstate.SourcePackage {
		sentence += ", read from " + state.Source.File
	} else {
		sentence += ", read from the " + state.Source.Profile + " repository"
		if state.Source.Mode != "" {
			sentence += " (" + state.Source.Mode + ")"
		}
	}
	return sentence + " at " + string(state.Depth) + " depth."
}

// --- shared small renderings ------------------------------------------------

// refText renders a reference as a link when the referenced object has a pane
// on this page, and as plain text when it does not: a reference the document
// does not describe is still a fact, not a dead link.
func (p *page) refText(ref designstate.Ref) string {
	identity := designstate.Identity{ObjectType: ref.ObjectType, Name: ref.Name, OI: ref.OI}
	label := "<span class=\"type\">" + p.Esc(ref.ObjectType) + "</span> " + p.Esc(displayName(identity))
	if id, ok := p.paneFor(identity); ok {
		return "<a href=\"#" + id + "\">" + label + "</a>"
	}
	return label
}

// typeCounts is the inventory by object type, in objects[] order, which
// Normalize already sorted by type.
func (p *page) typeCounts() []reviewhtml.Chip {
	var chips []reviewhtml.Chip
	for _, object := range p.state.Objects {
		objectType := object.Identity.ObjectType
		if len(chips) > 0 && chips[len(chips)-1].Value == objectType {
			chips[len(chips)-1].Count++
			continue
		}
		chips = append(chips, reviewhtml.Chip{Value: objectType, Label: objectType, Count: 1})
	}
	return chips
}

// sortedKeys is for the aggregations that group through a map: the map made
// the counts, and the sort makes the rendering deterministic again.
func sortedKeys(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func propertiesInline(properties []designstate.Property) string {
	parts := make([]string, 0, len(properties))
	for _, property := range properties {
		parts = append(parts, property.Name+"="+property.Value)
	}
	return strings.Join(parts, "; ")
}

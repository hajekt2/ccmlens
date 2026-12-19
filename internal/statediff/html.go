package statediff

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/reviewhtml"
)

// The review bundle.
//
// This is the diff as one file a reviewer opens in a browser, laid out the way
// a pull request is reviewed: the findings as a tree on the left, and on the
// right every finding as a card in the tree's order, scrolled continuously,
// with the tree following the scroll. It exists because a review of a real
// deployment can have many findings over many objects, and both halves of that
// are needed at once: the tree says where in the design a change sits, and the
// stream lets a reviewer read every change without clicking through each one.
//
// It is the same document the text and Markdown renderings are and it adds no
// second implementation of anything that decides what a difference looks like.
// The header comes from Summarize, the arrangement from ArrangeFindings, and
// every changed field from DescribeChange, exactly as the other two. What this
// file adds is presentation over those lines: a scalar change split into a
// before and an after cell, a patch laid out with line numbers and markers in
// gutters, and the words that differ between a removed and an added line
// highlighted - all computed here, in Go, from the lines DescribeChange
// already produced, so the text and Markdown renderings are untouched.
//
// The page shell - the builder, the header bar, the base style, the script -
// is internal/reviewhtml, shared with the design-state description page, so
// the two review pages this tool renders look and behave alike. The script
// scrolls, filters, folds, and remembers which cards were marked viewed; it
// never renders a value, so a difference reads identically in all four formats.
//
// Two properties are kept deliberately. Every string that reaches the page is
// design data and goes through one escape, so a name cannot become markup. And
// the page degrades: without script the cards stack in tree order and the tree
// is native <details>, so the file prints, greps, and reads as the text report
// does.

// cardLineBudget is how many diff rows a card shows before it folds the rest
// behind a "show more" control, so one long card cannot push every other
// finding a screen further away.
const cardLineBudget = 60

// tallCardRows is how many rows make a card tall enough that its header
// should stay on screen while the card scrolls. A shorter card's header
// scrolls away with its body: held back, it would only slide under the
// group heading as the card ends, and read as a header cut off.
const tallCardRows = 12

// FormatHTML renders a whole diff as a self-contained HTML review page.
func FormatHTML(result Result) string {
	page := &htmlPage{}
	rendered := Summarize(result)
	layout := arrangeForPage(ArrangeFindings(result.Findings))

	page.Open(pageTitle(result), diffStyle)
	page.writeHeader(result, rendered)
	page.Raw("<div class=\"layout\">\n")
	page.writeTree(result, layout)
	page.Raw("<main class=\"detail stream\" id=\"detail\" data-review=\"" + page.Esc(resultDigest(result)) + "\">\n")
	page.Raw("<div class=\"detail-inner\">\n")
	page.writeOverview(result, rendered)
	page.writeStream(layout)
	page.Raw("</div>\n</main>\n</div>\n")
	page.Close()
	return page.String()
}

// pageTitle names the tab: the subject and the verdict, which is what a reviewer
// with six of these open tells them apart by.
func pageTitle(result Result) string {
	subject := subjectName(result)
	if subject == "" {
		return "Exstream design state diff"
	}
	return "Exstream design state diff: " + subject + " (" + string(result.Summary.Verdict) + ")"
}

func subjectName(result Result) string {
	if result.Right.Subject.Name != "" {
		return result.Right.Subject.Name
	}
	return result.Left.Subject.Name
}

// resultDigest names this comparison for the viewed marks a reader leaves in
// the browser. It is a digest of the whole result, so a mark left on one
// review is never read back on another whose card numbering happens to agree,
// and it is deterministic, so reopening the same file finds its marks again.
func resultDigest(result Result) string {
	encoded, err := json.Marshal(result)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:8])
}

// htmlPage is the shared page builder plus this page's own writers.
type htmlPage struct {
	reviewhtml.Page
}

// --- classification marks ---------------------------------------------------

// glyphs are the one-letter marks a row and a card wear for their
// classification. The letter is for the eye; the full word is always the
// element's title and accessible name, so nothing is said by colour or letter
// alone.
var glyphs = map[string]string{
	Added:           "A",
	Removed:         "D",
	Moved:           "M",
	ContentChanged:  "C",
	PropertyChanged: "P",
	Unchanged:       "=",
	NotComparable:   "?",
}

var classificationOrder = []string{Added, Removed, Moved, ContentChanged, PropertyChanged, Unchanged, NotComparable}

func (page *htmlPage) glyph(classification string) string {
	letter := glyphs[classification]
	if letter == "" {
		letter = "?"
	}
	return "<span class=\"g cls-" + page.Esc(classification) + "\" title=\"" + page.Esc(classification) +
		"\" aria-label=\"" + page.Esc(classification) + "\" role=\"img\">" + page.Esc(letter) + "</span>"
}

// glyphCounts is a branch's findings by classification as small marks with
// counts, in the summary's order.
func (page *htmlPage) glyphCounts(counts map[string]int) string {
	var out strings.Builder
	out.WriteString("<span class=\"counts\">")
	for _, classification := range classificationOrder {
		if counts[classification] == 0 {
			continue
		}
		out.WriteString("<span class=\"gc\" title=\"" + page.Esc(pluralize(counts[classification], classification, classification)) + "\">" +
			page.glyph(classification) + strconv.Itoa(counts[classification]) + "</span>")
	}
	out.WriteString("</span>")
	return out.String()
}

// --- arrangement for the page -----------------------------------------------

// pageLayout is the arranged findings as this page walks them: the tree, the
// card id of every finding in tree order, and the stream of groups the cards
// are written in. The ids are assigned in one walk that both the tree and the
// stream read, so a row and its card cannot disagree.
type pageLayout struct {
	tree FindingTree
	// resources is true when the unplaced findings hang under the single
	// application root as a Resources branch rather than after a divider.
	resources bool
	ids       map[*Finding]string
	groups    []streamGroup
}

// streamGroup is one run of cards under one position in the hierarchy.
type streamGroup struct {
	crumb []reviewhtml.CrumbPart
	items []streamItem
}

type streamItem struct {
	id      string
	finding *Finding
	more    int
}

// arrangeForPage decides where unplaced findings go and numbers every finding.
//
// A repository diff of one application has one root, the application, and
// every data file, queue, function, rule, and variable it changed belongs to
// that application even though no node places it: so they hang under the root
// as Resources, grouped by type, where a reader looking at the application
// finds them. Without a single application root - a package diff, where no
// finding is placed at all, or a diff whose placements start somewhere else -
// the groups follow the hierarchy as the text rendering prints them, because
// naming an owner the document does not name would be inventing one.
func arrangeForPage(tree FindingTree) pageLayout {
	layout := pageLayout{tree: tree, ids: map[*Finding]string{}}
	layout.resources = len(tree.Placed) == 1 && tree.Placed[0].Element.ObjectType == designstate.ObjectTypeApplication &&
		len(tree.Unplaced) > 0
	next := 0
	add := func(group *streamGroup, finding *Finding, more int) {
		next++
		id := "f" + strconv.Itoa(next)
		layout.ids[finding] = id
		group.items = append(group.items, streamItem{id: id, finding: finding, more: more})
	}
	var walk func(node *TreeNode, crumb []reviewhtml.CrumbPart)
	walk = func(node *TreeNode, crumb []reviewhtml.CrumbPart) {
		here := append(append([]reviewhtml.CrumbPart(nil), crumb...), crumbPart(node.Element))
		if len(node.Findings) > 0 {
			group := streamGroup{crumb: here}
			for index := range node.Findings {
				add(&group, &node.Findings[index].Finding, node.Findings[index].More)
			}
			layout.groups = append(layout.groups, group)
		}
		for _, child := range node.Children {
			walk(child, here)
		}
	}
	for _, root := range tree.Placed {
		walk(root, nil)
	}
	for index := range tree.Unplaced {
		unplaced := &tree.Unplaced[index]
		group := streamGroup{crumb: layout.unplacedCrumb(unplaced.ObjectType)}
		for findingIndex := range unplaced.Findings {
			add(&group, &unplaced.Findings[findingIndex], 0)
		}
		layout.groups = append(layout.groups, group)
	}
	return layout
}

// unplacedCrumb is where a card of an unplaced type says it sits.
func (layout pageLayout) unplacedCrumb(objectType string) []reviewhtml.CrumbPart {
	if layout.resources {
		return []reviewhtml.CrumbPart{
			crumbPart(layout.tree.Placed[0].Element),
			{Text: "Resources", Title: "not placed by any node; held by the application", Muted: true},
			{Text: objectType},
		}
	}
	if len(layout.tree.Placed) > 0 {
		return []reviewhtml.CrumbPart{{Text: "Not placed in the hierarchy", Muted: true}, {Text: objectType}}
	}
	return []reviewhtml.CrumbPart{{Text: objectType}}
}

func crumbPart(element designstate.PathElement) reviewhtml.CrumbPart {
	return reviewhtml.CrumbPart{Text: element.Name, Title: ElementText(element)}
}

// --- header ---------------------------------------------------------------

// writeHeader is the bar every rendering's four lines become: the verdict as a
// pill whose colour says which of the four it is, the change counts as the
// chips that also filter, the achievable coverage as a meter, and the meaning,
// coverage, changes, and headline sentences whole under Details, because the
// meaning is still what says what the colour does and does not allow.
func (page *htmlPage) writeHeader(result Result, rendered RenderedSummary) {
	var details strings.Builder
	details.WriteString("<dl>\n")
	details.WriteString("<dt>verdict</dt><dd>" + page.Esc(rendered.Verdict) + "</dd>\n")
	details.WriteString("<dt>meaning</dt><dd>" + page.Esc(rendered.Meaning) + "</dd>\n")
	details.WriteString("<dt>coverage</dt><dd>" + page.Esc(rendered.Coverage) + "</dd>\n")
	details.WriteString("<dt>changes</dt><dd>" + page.Esc(rendered.Changes) + "</dd>\n")
	details.WriteString("<dt>left</dt><dd>" + page.Esc(sideText(result.Left)) + "</dd>\n")
	details.WriteString("<dt>right</dt><dd>" + page.Esc(sideText(result.Right)) + "</dd>\n")
	details.WriteString("</dl>\n")
	details.WriteString("<p class=\"headline\">" + page.Esc(rendered.Headline) + "</p>\n")

	subjectType := result.Right.Subject.ObjectType
	if subjectType == "" {
		subjectType = result.Left.Subject.ObjectType
	}
	comparability := result.Summary.Comparability
	page.WriteHeader(reviewhtml.Header{
		Title:       "Design state diff",
		SubjectType: subjectType,
		Subject:     subjectName(result),
		Badge:       sourceBadge(result),
		BadgeTitle:  "left: " + sideText(result.Left) + "; right: " + sideText(result.Right),
		Pill:        rendered.Verdict,
		PillClass:   "verdict verdict-" + rendered.Verdict,
		Chips:       findingChips(result.Findings),
		Meter: &reviewhtml.Meter{
			Percent: comparability.AchievableFieldCoveragePercent,
			Label:   "coverage",
			Title:   rendered.Coverage,
		},
		Progress: len(result.Findings) > 0,
		Details:  details.String(),
	})
}

// sourceBadge is the one phrase that frames the two sides: the source kind,
// and for two repository reads of one profile the two modes compared.
func sourceBadge(result Result) string {
	left, right := result.Left.Source, result.Right.Source
	if left.Type != right.Type {
		return string(left.Type) + " \u2192 " + string(right.Type)
	}
	if left.Type == designstate.SourceRepository && left.Mode != "" && right.Mode != "" {
		// Only a repository has modes, so the two modes say the source too;
		// the hover spells both sides whole.
		return left.Mode + " \u2192 " + right.Mode
	}
	return string(left.Type)
}

func sideText(side Side) string {
	row := markdownSideRow("", side)
	return strings.Join([]string{row[1], row[2], "depth " + row[3], row[4], row[5] + " objects", row[6] + " nodes"}, "; ")
}

// findingChips is one chip per classification the result carries, with its
// count, in the summary's order. A classification with no findings gets no
// chip: a filter for something that is not there is a question answered wrong.
func findingChips(findings []Finding) []reviewhtml.Chip {
	counts := map[string]int{}
	for _, finding := range findings {
		counts[finding.Classification]++
	}
	var chips []reviewhtml.Chip
	for _, classification := range classificationOrder {
		if counts[classification] == 0 {
			continue
		}
		chips = append(chips, reviewhtml.Chip{
			Value: classification,
			Label: classification,
			Count: counts[classification],
			Class: "cls-" + classification,
			Glyph: glyphs[classification],
		})
	}
	return chips
}

// --- tree -----------------------------------------------------------------

// writeTree is the left column: the search box and the findings as nested
// <details>, in the order ArrangeFindings gives them. Each leaf carries the id
// of its card.
func (page *htmlPage) writeTree(result Result, layout pageLayout) {
	page.Raw("<nav class=\"tree\" aria-label=\"Findings\">\n")
	page.WriteTools("Filter findings")

	page.Raw("<ul class=\"nodes\">\n")
	page.Raw("<li class=\"leaf overview\"><a href=\"#overview\" data-pane=\"overview\"><span class=\"g g-overview\" aria-hidden=\"true\">i</span> <span class=\"name\">Overview</span></a></li>\n")
	if len(result.Findings) == 0 {
		page.Raw("<li class=\"none\">no findings emitted</li>\n")
	}
	for _, root := range layout.tree.Placed {
		var after func()
		if layout.resources {
			after = func() { page.writeResources(layout) }
		}
		page.writeTreeNode(root, layout, after)
	}
	if !layout.resources {
		if len(layout.tree.Placed) > 0 && len(layout.tree.Unplaced) > 0 {
			page.Raw("<li class=\"divider\">Not placed in the hierarchy</li>\n")
		}
		for _, group := range layout.tree.Unplaced {
			page.writeTypeGroup(group, layout, true)
		}
	}
	page.Raw("</ul>\n</nav>\n")
}

// writeResources is the Resources branch under the application root: one
// folded sub-branch per object type, each with its counts, so the reader sees
// that variables changed without forty variable rows pushing the documents
// off the screen.
func (page *htmlPage) writeResources(layout pageLayout) {
	counts := map[string]int{}
	total := 0
	for _, group := range layout.tree.Unplaced {
		for _, finding := range group.Findings {
			counts[finding.Classification]++
			total++
		}
	}
	page.Raw("<li class=\"branch resources\"><details open><summary title=\"" +
		page.Esc(pluralize(total, "finding no node places", "findings no node places")) + "\">" +
		"<span class=\"label group-label\">Resources</span>" + page.glyphCounts(counts) + "</summary>\n<ul>\n")
	for _, group := range layout.tree.Unplaced {
		page.writeTypeGroup(group, layout, false)
	}
	page.Raw("</ul>\n</details></li>\n")
}

func (page *htmlPage) writeTypeGroup(group TypeGroup, layout pageLayout, open bool) {
	counts := map[string]int{}
	for _, finding := range group.Findings {
		counts[finding.Classification]++
	}
	state := ""
	if open {
		state = " open"
	}
	page.Raw("<li class=\"branch\"><details" + state + "><summary title=\"" + page.Esc(group.ObjectType+": "+group.Counts) + "\">" +
		"<span class=\"label\"><span class=\"type\">" + page.Esc(group.ObjectType) + "</span></span>" +
		page.glyphCounts(counts) + "</summary>\n<ul>\n")
	for index := range group.Findings {
		page.writeLeaf(&group.Findings[index], layout, 0, false)
	}
	page.Raw("</ul>\n</details></li>\n")
}

// writeTreeNode writes one ancestor as a collapsible branch. Every branch of
// the hierarchy starts open: a diff is the objects that changed, which is a
// short list. after, when set, writes more rows at the end of this branch,
// which is where the Resources branch hangs under the application.
func (page *htmlPage) writeTreeNode(node *TreeNode, layout pageLayout, after func()) {
	counts := map[string]int{}
	countClassifications(node, counts)
	if after != nil {
		for _, group := range layout.tree.Unplaced {
			for _, finding := range group.Findings {
				counts[finding.Classification]++
			}
		}
	}
	page.Raw("<li class=\"branch\"><details open><summary title=\"" + page.Esc(ElementText(node.Element)) + "\">" +
		"<span class=\"label\"><span class=\"type\">" + page.Esc(node.Element.ObjectType) + "</span> " +
		"<span class=\"name\">" + page.Esc(node.Element.Name) + "</span></span>" +
		page.glyphCounts(counts) + "</summary>\n<ul>\n")
	for index := range node.Findings {
		page.writeLeaf(&node.Findings[index].Finding, layout, node.Findings[index].More, true)
	}
	for _, child := range node.Children {
		page.writeTreeNode(child, layout, nil)
	}
	if after != nil {
		after()
	}
	page.Raw("</ul>\n</details></li>\n")
}

func countClassifications(node *TreeNode, counts map[string]int) {
	for _, placed := range node.Findings {
		counts[placed.Finding.Classification]++
	}
	for _, child := range node.Children {
		countClassifications(child, counts)
	}
}

// writeLeaf writes one finding's entry in the tree, under the id the layout
// gave it, which is its card's id. Inside a type group the type is the
// group's own name and the row leaves it out, which is the width a long name
// needs.
func (page *htmlPage) writeLeaf(finding *Finding, layout pageLayout, morePlacements int, showType bool) {
	id := layout.ids[finding]
	// The title repeats the line, because the column truncates a long name and
	// a hover is how a truncated name is read.
	title := finding.Classification + " " + finding.ObjectType + " " + finding.Name
	page.Raw("<li class=\"leaf\" data-class=\"" + page.Esc(finding.Classification) + "\">" +
		"<a href=\"#" + id + "\" data-pane=\"" + id + "\" title=\"" + page.Esc(title) + "\">" +
		page.glyph(finding.Classification) + " ")
	if showType {
		page.Raw("<span class=\"type\">" + page.Esc(finding.ObjectType) + "</span> ")
	}
	page.Raw("<span class=\"name\">" + page.Esc(finding.Name) + "</span>")
	if morePlacements > 0 {
		page.Raw(" <span class=\"more\" title=\"" +
			page.Esc(pluralize(morePlacements, "more placement", "more placements")) + "\">+" +
			strconv.Itoa(morePlacements) + "</span>")
	}
	page.Raw("</a></li>\n")
}

// --- stream ---------------------------------------------------------------

// writeStream writes every finding as a card, in tree order, each run of cards
// under the heading of the position they share. The heading sticks while its
// cards scroll, so a reader deep in a long section still sees where they are.
func (page *htmlPage) writeStream(layout pageLayout) {
	for _, group := range layout.groups {
		page.Raw("<section class=\"group\">\n<h2 class=\"group-head crumbs\" title=\"" + page.Esc(reviewhtml.CrumbText(group.crumb)) + "\">" +
			page.Crumb(group.crumb) + " <span class=\"n\">" + strconv.Itoa(len(group.items)) + "</span></h2>\n")
		for _, item := range group.items {
			page.writeCard(item, group.crumb)
		}
		page.Raw("</section>\n")
	}
}

// writeCard writes one finding in full: a header that stays on screen while
// the card scrolls, the facts the Markdown rendering states, and every changed
// field through DescribeFinding.
func (page *htmlPage) writeCard(item streamItem, crumb []reviewhtml.CrumbPart) {
	finding := item.finding
	detail := DescribeFinding(*finding)
	body := &cardBody{}
	page.writeCardBody(body, *finding, detail, crumb, item.more)

	class := "pane card finding"
	if body.rows > cardLineBudget {
		class += " folded"
	}
	if body.rows >= tallCardRows {
		class += " tall"
	}
	page.Raw("<section class=\"" + class + "\" id=\"" + item.id + "\" data-class=\"" + page.Esc(finding.Classification) + "\">\n")
	page.Raw("<div class=\"card-head\">")
	page.Raw("<button type=\"button\" class=\"caret\" aria-expanded=\"true\" aria-label=\"Collapse or expand this finding\" title=\"Collapse or expand\"></button>")
	page.Raw("<h3 class=\"card-title\">" + page.glyph(finding.Classification) +
		" <span class=\"cls-word\">" + page.Esc(finding.Classification) + "</span>" +
		" <span class=\"type\">" + page.Esc(finding.ObjectType) + "</span>" +
		" <code class=\"name\">" + page.Esc(finding.Name) + "</code></h3>")
	// The position is the sticky group heading above the card, so the header
	// does not repeat it; the permalink still names it for a reader who
	// copies the link or hears it.
	changed := len(finding.Changes) + len(finding.ChangedFields)
	if changed > 0 {
		page.Raw("<span class=\"nfields\">" + page.Esc(pluralize(changed, "field changed", "fields changed")) + "</span>")
	}
	page.Raw("<label class=\"viewed\" title=\"Mark as viewed (v)\"><input type=\"checkbox\" class=\"viewed-box\"> Viewed</label>")
	where := "Link to this finding"
	if len(crumb) > 0 {
		where += " in " + reviewhtml.CrumbText(crumb)
	}
	page.Raw("<a class=\"permalink\" href=\"#" + item.id + "\" title=\"" + page.Esc(where) + "\" aria-label=\"" + page.Esc(where) + "\">#</a>")
	page.Raw("</div>\n<div class=\"card-body\">\n")
	page.Raw(body.String())
	if body.rows > cardLineBudget {
		page.Raw("<button type=\"button\" class=\"more-lines\">Show " +
			page.Esc(pluralize(body.rows-cardLineBudget, "more line", "more lines")) + "</button>\n")
	}
	page.Raw("</div>\n</section>\n")
}

// cardBody is one card's body as it is built, with the count of diff rows it
// holds, which decides whether the card starts folded.
type cardBody struct {
	strings.Builder
	rows int
}

func (page *htmlPage) writeCardBody(out *cardBody, finding Finding, detail FindingDetail, crumb []reviewhtml.CrumbPart, morePlacements int) {
	if finding.Placements != nil && len(finding.Placements.Paths) > 0 {
		parts := make([]string, 0, len(finding.Placements.Paths[0].Path))
		for _, element := range finding.Placements.Paths[0].Path {
			parts = append(parts, ElementText(element))
		}
		if len(parts) > 0 {
			out.WriteString("<p class=\"placement\">Placed in " + page.Esc(strings.Join(parts, " > ")))
			if morePlacements > 0 {
				out.WriteString(" (+" + page.Esc(pluralize(morePlacements, "more placement", "more placements")) + ")")
			}
			out.WriteString(".</p>\n")
		}
		page.writePlacementList(out, finding.Placements)
	}

	facts := []string{fmt.Sprintf("compared %d fields, %d not comparable", finding.ComparedFields, finding.NotComparableFields)}
	if finding.LeftName != "" {
		facts = append(facts, "was named <code>"+page.Esc(finding.LeftName)+"</code>")
	}
	if finding.OI != 0 {
		facts = append(facts, fmt.Sprintf("oi %d", finding.OI))
	}
	if finding.PairedBy != "" {
		facts = append(facts, "paired by "+page.Esc(finding.PairedBy))
	}
	if finding.Side != "" {
		facts = append(facts, "held by the "+page.Esc(finding.Side)+" document only")
	}
	if finding.LeftCount != 0 || finding.RightCount != 0 {
		facts = append(facts, fmt.Sprintf("%d left and %d right objects", finding.LeftCount, finding.RightCount))
	}
	out.WriteString("<p class=\"facts\">" + strings.Join(facts, "; ") + ".</p>\n")
	if finding.Reason != "" {
		out.WriteString("<p class=\"reason\">" + page.Esc(finding.Reason) + "</p>\n")
	}
	if finding.Side != "" && len(finding.Changes) == 0 {
		page.writeOneSided(out, finding)
	}

	// Scalars first, as one before-and-after table, then every field that has a
	// breakdown as its own block, each in DescribeFinding's order.
	var scalars []int
	for index, change := range detail.Changes {
		if len(change.Lines) == 0 {
			scalars = append(scalars, index)
		}
	}
	if len(scalars) > 0 {
		out.WriteString("<table class=\"fields\">\n<thead><tr><th>Field</th><th>Before</th><th>After</th></tr></thead>\n<tbody>\n")
		for _, index := range scalars {
			page.writeScalarRow(out, finding.Changes[index], detail.Changes[index])
		}
		out.WriteString("</tbody>\n</table>\n")
	}
	for _, change := range detail.Changes {
		if len(change.Lines) > 0 {
			page.writeChange(out, change)
		}
	}
	if note := detail.Note(); note != "" {
		out.WriteString("<p class=\"note\">" + page.Esc(note) + "</p>\n")
	}
	for _, field := range finding.ChangedFields {
		out.WriteString("<p class=\"group-field\"><code>" + page.Esc(field) + "</code> differs under every possible pairing.</p>\n")
	}
	if len(finding.NotComparable) > 0 {
		out.WriteString("<details class=\"not-comparable\"><summary>Not comparable (" + strconv.Itoa(len(finding.NotComparable)) + ")</summary>\n<ul>\n")
		for _, entry := range finding.NotComparable {
			out.WriteString("<li><code>" + page.Esc(entry.Field) + "</code>: " + page.Esc(entry.Side) +
				" (" + page.Esc(string(entry.LeftState)) + "/" + page.Esc(string(entry.RightState)) + ")")
			if entry.Reason != "" {
				out.WriteString(" <span class=\"why\">" + page.Esc(entry.Reason) + "</span>")
			}
			out.WriteString("</li>\n")
		}
		out.WriteString("</ul>\n</details>\n")
	}
}

// writeOneSided is the body of an object only one side holds: what the result
// states about it, as all-added or all-removed rows, the way a pull request
// shows a new file.
//
// A diff result carries a one-sided object's identity and placement and not
// its body - no properties, wording, code, or settings - because the
// comparison has nothing to compare them with, and the result schema is the
// contract. So the card shows exactly what the result holds and says where the
// rest is, rather than inventing a body or leaving the card blank.
func (page *htmlPage) writeOneSided(out *cardBody, finding Finding) {
	added := finding.Side == SideRight
	class, mark := "del", "-"
	if added {
		class, mark = "add", "+"
	}
	rows := [][2]string{{"object_type", finding.ObjectType}, {"name", finding.Name}}
	if finding.OI != 0 {
		rows = append(rows, [2]string{"oi", strconv.FormatInt(finding.OI, 10)})
	}
	if placement := PlacementText(finding.Placements); placement != "" {
		rows = append(rows, [2]string{"placement", placement})
	}
	out.WriteString("<table class=\"diff one-sided\"><colgroup><col class=\"c-key\"><col class=\"c-m\"><col></colgroup><tbody>\n")
	for _, row := range rows {
		out.rows++
		out.WriteString("<tr class=\"" + class + "\"><td class=\"key\">" + page.Esc(row[0]) + "</td><td class=\"m\">" + mark +
			"</td><td class=\"code\">" + page.Esc(row[1]) + "</td></tr>\n")
	}
	out.WriteString("</tbody></table>\n")
	document := "right"
	if !added {
		document = "left"
	}
	out.WriteString("<p class=\"note\">The diff result carries this object's identity and placement only; its properties, wording, and code are in the " +
		document + " side's design state.</p>\n")
}

// writePlacementList lists every placement the document carries when there is
// more than the one the breadcrumb shows, folded, because twenty documents
// sharing a footer is a fact worth having and not worth reading first.
func (page *htmlPage) writePlacementList(out *cardBody, placements *Placements) {
	if placements == nil || len(placements.Paths) < 2 {
		return
	}
	out.WriteString("<details class=\"placements\"><summary>All placements (" + strconv.Itoa(placements.Count) + ")</summary>\n<ul>\n")
	for _, placement := range placements.Paths {
		parts := make([]string, 0, len(placement.Path))
		for _, element := range placement.Path {
			parts = append(parts, ElementText(element))
		}
		out.WriteString("<li>" + page.Esc(strings.Join(parts, " > ")) + "</li>\n")
	}
	if rest := placements.Count - len(placements.Paths); rest > 0 {
		out.WriteString("<li class=\"note\">... " + page.Esc(pluralize(rest, "more placement", "more placements")) +
			" not listed here; the JSON document carries the count</li>\n")
	}
	out.WriteString("</ul>\n</details>\n")
}

// writeScalarRow writes one scalar change as a field, a before, and an after,
// with the characters that differ marked inside each.
//
// The two cells are the two values DescribeChange joined with an arrow. They
// are rendered again here from the change itself, the same way, and used only
// when they spell exactly the summary DescribeChange wrote: a value whose own
// text holds an arrow, or a shape this page does not know, falls back to the
// summary in one cell rather than to a split the summary does not support.
func (page *htmlPage) writeScalarRow(out *cardBody, change Change, detail ChangeDetail) {
	out.WriteString("<tr><td><code class=\"field\">" + page.Esc(detail.Field) + "</code></td>")
	before, after, ok := scalarSides(change)
	if !ok || before+" -> "+after != detail.Summary {
		out.WriteString("<td colspan=\"2\"><code>" + page.Esc(detail.Summary) + "</code></td></tr>\n")
		return
	}
	beforeHTML, afterHTML := highlightPair(before, after)
	out.WriteString("<td class=\"before\"><code>" + beforeHTML + "</code></td><td class=\"after\"><code>" + afterHTML + "</code></td></tr>\n")
}

// scalarSides renders the two sides of a change the way DescribeChange's
// scalar summary does.
func scalarSides(change Change) (string, string, bool) {
	if change.Delta != nil {
		return "", "", false
	}
	left, right := canonicalValue(change.Left), canonicalValue(change.Right)
	if summary, ok := versionSummary(change.Field, left, right); ok {
		before, after, found := strings.Cut(summary, " -> ")
		return before, after, found
	}
	return renderCanonical(left, valueWidth), renderCanonical(right, valueWidth), true
}

// --- diff blocks --------------------------------------------------------------

// diffRow is one rendered line of a change: its kind, the old and new
// positions for the gutters, the marker, and the line's own text as markup.
type diffRow struct {
	kind     string
	old, new string
	marker   string
	text     string
	content  string
	highlite bool
}

// writeChange writes one changed field with a breakdown: the summary as the
// heading line, and the lines as a unified diff whose gutters carry the old
// and new line numbers - or, for a list, the entry positions - and whose
// markers carry the patch marks, so the text column is the content alone.
func (page *htmlPage) writeChange(out *cardBody, change ChangeDetail) {
	rows := diffRows(change.Lines)
	pairHighlights(rows)
	plain := true
	for _, row := range rows {
		if row.old != "" || row.new != "" {
			plain = false
			break
		}
	}
	blockClass := "change"
	if out.rows >= cardLineBudget {
		blockClass += " ovf"
	}
	out.WriteString("<div class=\"" + blockClass + "\"><div class=\"change-head\"><code class=\"field\">" + page.Esc(change.Field) +
		"</code> <span class=\"change-summary\">" + page.Esc(change.Summary) + "</span></div>\n")
	tableClass := "diff"
	if plain {
		tableClass += " plain"
	}
	// The column widths are stated, because a fixed table takes them from its
	// first row, and a hunk header that spans the gutters has none to give.
	out.WriteString("<table class=\"" + tableClass + "\"><colgroup><col class=\"c-ln\"><col class=\"c-ln\"><col class=\"c-m\"><col></colgroup><tbody>\n")
	for _, row := range rows {
		class := row.kind
		if out.rows >= cardLineBudget {
			class = strings.TrimSpace(class + " ovf")
		}
		out.rows++
		if class != "" {
			out.WriteString("<tr class=\"" + class + "\">")
		} else {
			out.WriteString("<tr>")
		}
		if row.kind == "hunk" || row.kind == "elided" {
			out.WriteString("<td class=\"ln\" colspan=\"3\"></td><td class=\"code\">" + row.text + "</td></tr>\n")
			continue
		}
		out.WriteString("<td class=\"ln\">" + page.Esc(row.old) + "</td><td class=\"ln\">" + page.Esc(row.new) +
			"</td><td class=\"m\">" + page.Esc(row.marker) + "</td><td class=\"code\">" + row.text + "</td></tr>\n")
	}
	out.WriteString("</tbody></table></div>\n")
}

// diffRows reads the lines DescribeChange produced into rows. A patch over a
// body starts with a hunk header, and its rows are numbered from the headers;
// a list's delta starts each line with its mark and its position, and the
// position moves into the gutters; anything else is shown as it is, classed
// only where its own words say it was added or removed.
func diffRows(lines []string) []*diffRow {
	rows := make([]*diffRow, 0, len(lines))
	patch := fenceLanguage(lines) == "diff"
	body := patch && strings.HasPrefix(lines[0], "@@ ")
	oldLine, newLine := 0, 0
	for _, line := range lines {
		row := &diffRow{}
		rows = append(rows, row)
		if elided(line) {
			row.kind, row.text = "elided", escapeText(strings.TrimLeft(line, " "))
			continue
		}
		switch {
		case body:
			if strings.HasPrefix(line, "@@ ") {
				row.kind, row.text = "hunk", escapeText(line)
				oldLine, newLine = hunkStarts(line)
				continue
			}
			row.marker, row.content = line[:min(1, len(line))], line[min(1, len(line)):]
			switch row.marker {
			case "-":
				row.kind, row.old = "del", strconv.Itoa(oldLine)
				oldLine++
			case "+":
				row.kind, row.new = "add", strconv.Itoa(newLine)
				newLine++
			default:
				row.marker = ""
				row.old, row.new = strconv.Itoa(oldLine), strconv.Itoa(newLine)
				oldLine++
				newLine++
			}
			row.highlite = row.kind != ""
		case patch:
			mark, label, rest, ok := splitDeltaLine(line)
			if !ok {
				row.content = line
				break
			}
			row.content = rest
			left, right, moved := strings.Cut(label, "->")
			if !moved {
				right = left
			}
			switch mark {
			case "-":
				row.kind, row.marker, row.old = "del", "-", left
			case "+":
				row.kind, row.marker, row.new = "add", "+", right
			case "~":
				row.kind, row.marker, row.old, row.new = "mod", "~", left, right
				row.text = inlineMarks(rest)
			default:
				row.old, row.new = left, right
			}
			row.highlite = row.kind == "del" || row.kind == "add"
		default:
			row.content = line
			switch {
			case strings.Contains(line, "] added: "):
				row.kind = "add"
			case strings.Contains(line, "] removed: "):
				row.kind = "del"
			}
		}
		if row.text == "" {
			row.text = escapeText(row.content)
		}
	}
	return rows
}

// splitDeltaLine reads "~[1.2]  literal ..." into its mark, its position, and
// the rest.
func splitDeltaLine(line string) (mark, label, rest string, ok bool) {
	if len(line) < 3 || !strings.ContainsAny(line[:1], "-+~ ") || line[1] != '[' {
		return "", "", "", false
	}
	end := strings.IndexByte(line, ']')
	if end < 0 {
		return "", "", "", false
	}
	return line[:1], line[2:end], strings.TrimPrefix(line[end+1:], "  "), true
}

// hunkStarts reads the first old and new line numbers from "@@ -3,4 +3,5 @@".
func hunkStarts(header string) (int, int) {
	var oldStart, oldCount, newStart, newCount int
	if _, err := fmt.Sscanf(header, "@@ -%d,%d +%d,%d @@", &oldStart, &oldCount, &newStart, &newCount); err != nil {
		return 1, 1
	}
	return max(oldStart, 1), max(newStart, 1)
}

// pairHighlights marks the words that differ between a removed line and the
// added line that replaced it. A run of removed rows followed by a run of
// added rows pairs up in order, which is how a reader matches them.
func pairHighlights(rows []*diffRow) {
	for index := 0; index < len(rows); {
		if rows[index].kind != "del" || !rows[index].highlite {
			index++
			continue
		}
		start := index
		for index < len(rows) && rows[index].kind == "del" {
			index++
		}
		middle := index
		for index < len(rows) && rows[index].kind == "add" {
			index++
		}
		for offset := 0; offset < middle-start && middle+offset < index; offset++ {
			removed, added := rows[start+offset], rows[middle+offset]
			if !added.highlite {
				continue
			}
			removed.text, added.text = highlightPair(removed.content, added.content)
		}
	}
}

// highlightPair escapes two versions of one line and marks the tokens each
// does not share with the other. Where the two share no word at all the
// marking is dropped, because a line wholly highlighted says less than the
// row colour already does.
func highlightPair(left, right string) (string, string) {
	leftTokens, rightTokens := highlightTokens(left), highlightTokens(right)
	if len(leftTokens)*len(rightTokens) > alignmentBudget {
		return escapeText(left), escapeText(right)
	}
	operations := align(leftTokens, rightTokens)
	shared := 0
	for _, operation := range operations {
		if operation.kind == opEqual && strings.TrimSpace(leftTokens[operation.left]) != "" {
			shared++
		}
	}
	if shared == 0 {
		return escapeText(left), escapeText(right)
	}
	var leftOut, rightOut strings.Builder
	var leftMark, rightMark strings.Builder
	flush := func() {
		if leftMark.Len() > 0 {
			leftOut.WriteString("<span class=\"x\">" + escapeText(leftMark.String()) + "</span>")
			leftMark.Reset()
		}
		if rightMark.Len() > 0 {
			rightOut.WriteString("<span class=\"x\">" + escapeText(rightMark.String()) + "</span>")
			rightMark.Reset()
		}
	}
	for _, operation := range operations {
		switch operation.kind {
		case opEqual:
			flush()
			leftOut.WriteString(escapeText(leftTokens[operation.left]))
			rightOut.WriteString(escapeText(rightTokens[operation.right]))
		case opRemoved:
			leftMark.WriteString(leftTokens[operation.left])
		case opAdded:
			rightMark.WriteString(rightTokens[operation.right])
		}
	}
	flush()
	return leftOut.String(), rightOut.String()
}

// highlightTokens splits a line finer than the sentence tokenizer does: runs
// of letters and digits, runs of space, and every other character alone, so a
// changed digit in a date, a changed folder in a path, or one changed part of
// an underscored design name is marked as itself.
func highlightTokens(text string) []string {
	var tokens []string
	var current strings.Builder
	kind := -1
	for _, r := range text {
		next := 2
		switch {
		case r == ' ' || r == '\t':
			next = 0
		case r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 0x7f:
			next = 1
		}
		if current.Len() > 0 && (next != kind || next == 2) {
			tokens = append(tokens, current.String())
			current.Reset()
		}
		current.WriteRune(r)
		kind = next
	}
	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}
	return tokens
}

// inlineMarks renders the in-sentence edit a delta line spells with [-...-]
// and {+...+} as removed and added marks, escaping everything else.
func inlineMarks(text string) string {
	var out strings.Builder
	for len(text) > 0 {
		removed := strings.Index(text, "[-")
		added := strings.Index(text, "{+")
		at, open, close, class := -1, "", "", ""
		switch {
		case removed >= 0 && (added < 0 || removed < added):
			at, open, close, class = removed, "[-", "-]", "xd"
		case added >= 0:
			at, open, close, class = added, "{+", "+}", "xa"
		}
		if at < 0 {
			out.WriteString(escapeText(text))
			break
		}
		end := strings.Index(text[at+len(open):], close)
		if end < 0 {
			out.WriteString(escapeText(text))
			break
		}
		out.WriteString(escapeText(text[:at]))
		inner := text[at+len(open) : at+len(open)+end]
		out.WriteString("<span class=\"" + class + "\">" + escapeText(inner) + "</span>")
		text = text[at+len(open)+end+len(close):]
	}
	return out.String()
}

// escapeText is the package's handle on the page's one escape, for the
// helpers above that build markup before it reaches the page builder.
func escapeText(text string) string {
	return (&reviewhtml.Page{}).Esc(text)
}

// elided reports a line where the renderer says it cut something.
func elided(line string) bool {
	return strings.HasPrefix(strings.TrimLeft(line, " "), "... ")
}

// --- overview -------------------------------------------------------------

// writeOverview is the first card: the headline and the two inputs, and then
// everything else the text rendering prints between the header and the
// findings, in its order, each folded under a heading that states its gist.
func (page *htmlPage) writeOverview(result Result, rendered RenderedSummary) {
	page.Raw("<section class=\"pane card overview\" id=\"overview\">\n")
	page.Raw("<div class=\"card-head\"><h3 class=\"card-title\"><span class=\"g g-overview\" aria-hidden=\"true\">i</span> Overview</h3>" +
		"<span class=\"gist\">inputs, population, comparability, limits</span></div>\n<div class=\"card-body\">\n")
	page.Raw("<p class=\"headline\">" + page.Esc(rendered.Headline) + "</p>\n")

	page.Raw("<table class=\"inputs\">\n<thead><tr><th>Side</th><th>Subject</th><th>Source</th><th>Depth</th><th>Coverage</th><th>Objects</th><th>Nodes</th></tr></thead>\n<tbody>\n")
	for _, row := range [][]string{markdownSideRow("left", result.Left), markdownSideRow("right", result.Right)} {
		page.WriteRow(row)
	}
	page.Raw("</tbody>\n</table>\n")
	page.Raw("<p class=\"meta\">depth " + page.Esc(string(result.Depth)) + "; lineage " + page.Esc(string(result.Lineage)) +
		"; population " + page.Esc(string(result.Population)) + "; pairing " + page.Esc(result.PairingRule) + "</p>\n")

	population := result.PopulationReport
	line := fmt.Sprintf("paired %d; left only %d; right only %d", population.Paired, population.LeftOnly, population.RightOnly)
	if population.NotInSource > 0 {
		line += fmt.Sprintf("; %d outside the other source's boundary", population.NotInSource)
	}
	page.Raw("<details class=\"sub\"><summary><h3>Population</h3> <span class=\"gist\">" + page.Esc(line) + "</span></summary>\n")
	page.Raw("<p>" + page.Esc(line) + "</p>\n")
	if len(population.ByObjectType) > 0 {
		boundary := population.NotInSource > 0
		head := "<thead><tr><th>Object type</th><th>Left only</th><th>Right only</th>"
		if boundary {
			head += "<th>Not in source</th>"
		}
		page.Raw("<table>\n" + head + "</tr></thead>\n<tbody>\n")
		for _, row := range population.ByObjectType {
			cells := []string{row.ObjectType, strconv.Itoa(row.LeftOnly), strconv.Itoa(row.RightOnly)}
			if boundary {
				cells = append(cells, strconv.Itoa(row.NotInSource))
			}
			page.WriteRow(cells)
		}
		page.Raw("</tbody>\n</table>\n")
	}
	page.Raw("</details>\n")

	if changed := ChangedFields(result); len(changed) > 0 {
		// The field is a filter: clicking it puts the path in the search box, so
		// "what the differences are in" leads straight to the findings they are
		// in. The link is also a plain anchor so that without script it is
		// merely text.
		page.Raw("<details class=\"sub\" open><summary><h3>What the differences are in</h3> <span class=\"gist\">" +
			page.Esc(pluralize(len(changed), "field", "fields")) + "</span></summary>\n")
		page.Raw("<table>\n<thead><tr><th>Field</th><th>Changed</th><th>Compared</th></tr></thead>\n<tbody>\n")
		for _, row := range changed {
			page.Raw("<tr><td><a href=\"#\" class=\"filter\" data-search=\"" + page.Esc(row.Field) + "\" title=\"Filter the findings by this field\"><code>" + page.Esc(row.Field) +
				"</code></a></td><td>" + strconv.Itoa(row.Changed) + "</td><td>" + strconv.Itoa(row.Compared) + "</td></tr>\n")
		}
		page.Raw("</tbody>\n</table>\n</details>\n")
	}

	page.writeComparability(result)

	page.Raw("<details class=\"sub limits\"><summary><h3>Limits</h3> <span class=\"gist\">")
	if len(result.Limits) == 0 {
		page.Raw("none</span></summary>\n<p>None: every field of every paired object was compared.</p>\n")
	} else {
		page.Raw(page.Esc(pluralize(len(result.Limits), "limit", "limits")) + "</span></summary>\n<ul class=\"limits\">\n")
		for _, limit := range result.Limits {
			page.Raw("<li>" + page.Esc(limit) + "</li>\n")
		}
		page.Raw("</ul>\n")
	}
	page.Raw("</details>\n")

	if len(result.SubjectChanges) > 0 {
		page.Raw("<details class=\"sub\" open><summary><h3>Subject</h3> <span class=\"gist\">" +
			page.Esc(pluralize(len(result.SubjectChanges), "change", "changes")) + "</span></summary>\n")
		body := &cardBody{}
		for _, change := range result.SubjectChanges {
			detail := DescribeChange(change)
			if len(detail.Lines) == 0 {
				body.WriteString("<table class=\"fields\"><tbody>\n")
				page.writeScalarRow(body, change, detail)
				body.WriteString("</tbody></table>\n")
				continue
			}
			page.writeChange(body, detail)
		}
		page.Raw(body.String())
		page.Raw("</details>\n")
	}
	page.Raw("</div>\n</section>\n")
}

// writeComparability is the per-field table, folded, with the rows that say
// something first and the quiet ones stated as a count exactly as the text
// rendering states them.
func (page *htmlPage) writeComparability(result Result) {
	fields := result.Summary.Comparability.Fields
	quiet := 0
	for _, row := range fields {
		if row.NotComparable == 0 && row.Changed == 0 {
			quiet++
		}
	}
	page.Raw("<details class=\"sub comparability\"><summary><h3>Comparability by field</h3> <span class=\"gist\">" +
		page.Esc(pluralize(len(fields)-quiet, "field differed or was not comparable", "fields differed or were not comparable")) + "</span></summary>\n")
	page.Raw("<table>\n<thead><tr><th>Field</th><th>Compared</th><th>Changed</th><th>Not comparable</th><th>Left</th><th>Right</th><th>Both</th><th>By rule</th></tr></thead>\n<tbody>\n")
	for _, row := range fields {
		if row.NotComparable == 0 && row.Changed == 0 {
			continue
		}
		page.WriteRow([]string{row.Field, strconv.Itoa(row.Compared), strconv.Itoa(row.Changed), strconv.Itoa(row.NotComparable),
			strconv.Itoa(row.NotComparableLeft), strconv.Itoa(row.NotComparableRight), strconv.Itoa(row.NotComparableBoth),
			strconv.Itoa(row.NotComparableByRule)})
	}
	page.Raw("</tbody>\n</table>\n")
	if quiet > 0 {
		page.Raw("<p class=\"note\">" + page.Esc(pluralize(quiet, "further field was", "further fields were")) +
			" compared on every paired object and never differed; the JSON document lists each.</p>\n")
	}
	page.Raw("</details>\n")
}

// --- this page's own style ---------------------------------------------------
//
// Only what the diff alone needs lives here: the verdict pill, the
// classification colours, the stream with its sticky group headings and card
// headers, the before-and-after table, and the unified diff table. Everything
// the two review pages share is reviewhtml's base style, appended before
// these, so a rule here can narrow the shell but the shell cannot pick up a
// rule only this page means.
const diffStyle = `.verdict-differences-found{background:var(--del-bg);color:var(--del)}
.verdict-no-differences-found{background:var(--add-bg);color:var(--add)}
.verdict-no-differences-among-comparable-fields{background:var(--mod-bg);color:var(--mod)}
.verdict-nothing-comparable{background:var(--del-bg);color:var(--del)}
.g.cls-added{background:var(--add)}
.g.cls-removed{background:var(--del)}
.g.cls-moved{background:var(--moved)}
.g.cls-content-changed{background:var(--mod)}
.g.cls-property-changed{background:transparent;color:var(--mod);box-shadow:inset 0 0 0 1.5px var(--mod)}
.g.cls-unchanged{background:var(--unchanged)}
.g.cls-not-comparable{background:transparent;color:var(--nc);box-shadow:inset 0 0 0 1.5px var(--nc)}
.g.g-overview{background:var(--accent);font-style:italic}
.stream .group{margin:0 0 8px}
.stream{--gh:36px}
.stream .detail-inner{padding-bottom:70vh}
.stream .group-head{position:sticky;top:0;z-index:4;margin:0;padding:8px 2px 6px;font-size:12.5px;font-weight:600;color:var(--fg);background:var(--bg);height:var(--gh);border-bottom:1px solid var(--line-soft);box-shadow:0 4px 4px -4px var(--line)}
.stream .group-head .part.muted{color:var(--muted);font-weight:400}
.stream .group-head .n{color:var(--muted);font-weight:400;margin-left:6px}
.card{border:1px solid var(--line);border-radius:6px;margin:10px 0 14px;background:var(--bg);scroll-margin-top:calc(var(--gh) + 8px)}
.card.overview{scroll-margin-top:8px;margin-top:0}
.card-head{position:relative;top:auto;z-index:3;display:flex;align-items:center;gap:8px;padding:6px 10px;background:var(--panel);border-bottom:1px solid var(--line);border-radius:6px 6px 0 0;min-height:38px}
.card.tall>.card-head{position:sticky;top:var(--gh)}
.overview .card-head{position:static}
.overview .card-head .gist{color:var(--muted);font-size:12px}
.card-title{display:flex;align-items:center;gap:6px;margin:0;font-size:13.5px;font-weight:600;min-width:0;flex:0 1 auto;white-space:nowrap}
.card-title .name{font-size:13px;font-weight:600;overflow:hidden;text-overflow:ellipsis;min-width:0}
.card-title .cls-word{font-weight:500;font-size:12px;color:var(--muted)}
.card-head .nfields{color:var(--muted);font-size:12px;white-space:nowrap;margin-left:auto}
.card-head .viewed{margin-left:auto}
.card-head .nfields+.viewed{margin-left:0}
.card-head .viewed{display:inline-flex;align-items:center;gap:4px;font-size:12px;padding:1px 8px;border:1px solid var(--line);border-radius:6px;background:var(--bg);cursor:pointer;white-space:nowrap;user-select:none}
.card-head .viewed:has(input:checked){background:var(--sel);border-color:var(--sel-line)}
.card-head .viewed input{margin:0}
.card-head .permalink{color:var(--muted);text-decoration:none;font-size:13px;padding:0 2px}
.card-head .permalink:hover{color:var(--accent)}
.caret{flex:none;width:20px;height:20px;border:0;border-radius:4px;background:transparent;color:var(--muted);cursor:pointer;padding:0;font-size:11px;line-height:20px}
.caret::before{content:"\25BE"}
.caret:hover{background:var(--hover)}
.card.collapsed .caret::before{content:"\25B8"}
html:not(.js) .caret,html:not(.js) .card-head .viewed,html:not(.js) .more-lines{display:none}
.js .card.collapsed .card-body{display:none}
.js .card.collapsed .card-head{border-bottom:0;border-radius:6px}
.card.is-viewed .card-title{opacity:.7}
.card-body{padding:8px 14px 10px;overflow-x:auto}
.card-body>:first-child{margin-top:0}
.card-body .placement,.card-body .facts{font-size:12.5px}
.js .card.folded .ovf{display:none}
.more-lines{display:block;width:100%;margin:6px 0 2px;padding:5px;border:1px dashed var(--line);border-radius:6px;background:var(--panel);color:var(--accent);font:inherit;font-size:12.5px;cursor:pointer}
.more-lines:hover{background:var(--sel)}
.headline{margin:0 0 8px}
table.inputs td,table.inputs th{overflow-wrap:normal;white-space:nowrap}
table.inputs td:nth-child(3){white-space:normal;overflow-wrap:anywhere}
table.fields{width:100%;table-layout:fixed;margin:8px 0}
table.fields th:first-child,table.fields td:first-child{width:24%}
table.fields td.before{background:var(--del-bg)}
table.fields td.after{background:var(--add-bg)}
table.fields td code{font-size:12px;white-space:pre-wrap;overflow-wrap:anywhere}
.fields .before .x,.diff tr.del .x,.xd{background:var(--del-x);border-radius:2px}
.fields .after .x,.diff tr.add .x,.xa{background:var(--add-x);border-radius:2px}
.xd{text-decoration:line-through;text-decoration-color:var(--del)}
.change .change-head{display:flex;gap:8px;align-items:baseline;flex-wrap:wrap}
.change .change-head .change-summary{margin-left:0}
table.diff{width:100%;margin:0;border:0;border-collapse:collapse;font-family:ui-monospace,SFMono-Regular,"SF Mono",Menlo,Consolas,monospace;font-size:12px;line-height:1.5;table-layout:fixed}
table.diff td{border:0;padding:0 8px;vertical-align:top}
table.diff col.c-ln{width:4.6em}
table.diff col.c-key{width:9em}
table.diff td.key{color:var(--muted);font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Helvetica,Arial,sans-serif;border-right:1px solid var(--line-soft)}
table.one-sided{border:1px solid var(--line);border-radius:6px;margin:6px 0}
table.diff col.c-m{width:1.8em}
table.diff.plain col.c-ln{width:0}
table.diff.plain col.c-m{width:.8em}
table.diff td.ln{text-align:right;color:var(--muted);opacity:.75;user-select:none;border-right:1px solid var(--line-soft);font-variant-numeric:tabular-nums;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
table.diff td.m{text-align:center;user-select:none;color:var(--muted);padding:0}
table.diff td.code{white-space:pre-wrap;overflow-wrap:anywhere}
table.diff.plain td.ln{padding:0;border:0}
table.diff tr.add{background:var(--add-bg)}
table.diff tr.add td.ln{background:var(--add-x)}
table.diff tr.del{background:var(--del-bg)}
table.diff tr.del td.ln{background:var(--del-x)}
table.diff tr.mod{background:var(--mod-bg)}
table.diff tr.add td.m{color:var(--add)}
table.diff tr.del td.m{color:var(--del)}
table.diff tr.mod td.m{color:var(--mod)}
table.diff tr.hunk{background:var(--hunk-bg);color:var(--hunk)}
table.diff tr.hunk td{padding-top:2px;padding-bottom:2px}
table.diff tr.elided td.code{color:var(--muted);font-style:italic;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Helvetica,Arial,sans-serif}
details.sub{margin:6px 0;border-top:1px solid var(--line-soft);padding-top:4px}
details.sub>summary{list-style:none;display:flex;align-items:baseline;gap:10px;padding:2px 0}
details.sub>summary::-webkit-details-marker{display:none}
details.sub>summary::before{content:"\25B8";color:var(--muted);font-size:11px;width:10px}
details.sub[open]>summary::before{content:"\25BE"}
details.sub>summary h3{display:inline;margin:0;font-size:13.5px}
details.sub .gist{color:var(--muted);font-size:12.5px}
.limits li{margin:4px 0}
details.not-comparable{margin:6px 0;color:var(--muted)}
.why{color:var(--muted)}
@media print{.stream .group-head,.card-head{position:static}.js .card.folded .ovf,.js .card.collapsed .card-body{display:revert}.more-lines,.caret,.card-head .viewed{display:none}}
@media print{.stream .detail-inner{padding-bottom:0}}
@media (max-width:800px){.card-head{flex-wrap:wrap}}
`

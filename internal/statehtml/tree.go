package statehtml

import (
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
	"github.com/hajekt2/ccmlens/internal/reviewhtml"
)

// The tree is the document's own hierarchy, not an arrangement of it.
//
// nodes[] is already the traversal: ordered by the source's own ordinal, each
// node carrying its whole path with itself as the last element. Rebuilding the
// nesting is therefore a bookkeeping walk - each node hangs under the node
// whose path is its path minus itself - and no ordering or grouping decision
// is made here that the contract did not already make.
//
// Two kinds of row come out of it. A node whose identity resolves to an object
// in the inventory is a design object: its row is a link to the object's pane,
// and the same object placed five times is five rows onto one pane, because
// the five placements are the structure. A node that does not resolve is
// anonymous drawing structure - the blocks and logical cells inside a page -
// which is proof of how deep the extraction goes and noise when it buries the
// twenty named objects a reader navigates by. Those rows are folded into one
// "drawing objects" group per parent, muted, and step aside whenever a filter
// is active, because they carry nothing a search could match.
//
// Objects no node places - every variable, rule, data file, and font - belong
// to the application even though no node says where they sit, so under a
// single application root they hang as a Resources branch, one folded group
// per object type. A package document places nothing at all: its page shows a
// root built from the document's own subject with the type groups under it,
// and says in the tree that the package carries no hierarchy, rather than
// arranging the inventory into a containment it does not prove. Any other
// shape - several roots, a root that is not an application - keeps the groups
// after the hierarchy behind a divider, exactly as the diff page does.

// treeNode is one node of the rebuilt hierarchy.
type treeNode struct {
	node     *designstate.Node
	children []*treeNode
}

// buildTree rebuilds the nesting from the paths, and returns beside the roots
// the tree position of every node by its index. A node whose parent path is
// absent from the document - which no producer writes - is kept as a
// root rather than dropped: a misplaced row is recoverable, a silently
// discarded one is not.
func buildTree(nodes []designstate.Node) ([]*treeNode, []*treeNode) {
	byPath := make(map[string]*treeNode, len(nodes))
	at := make([]*treeNode, len(nodes))
	var roots []*treeNode
	for index := range nodes {
		node := &treeNode{node: &nodes[index]}
		at[index] = node
		byPath[pathKey(nodes[index].Path)] = node
		if parent, ok := byPath[pathKey(parentPath(nodes[index].Path))]; ok && len(nodes[index].Path) > 1 {
			parent.children = append(parent.children, node)
			continue
		}
		roots = append(roots, node)
	}
	return roots, at
}

func parentPath(path []designstate.PathElement) []designstate.PathElement {
	if len(path) == 0 {
		return nil
	}
	return path[:len(path)-1]
}

// pathKey identifies one position: every element's identity and sequence
// number, because the same object twice under one parent is two positions and
// only seq tells them apart.
func pathKey(path []designstate.PathElement) string {
	parts := make([]string, 0, len(path))
	for _, element := range path {
		parts = append(parts, element.ObjectType+"\x01"+element.Name+"\x01"+
			strconv.FormatInt(element.OI, 10)+"\x01"+strconv.FormatInt(element.Seq, 10))
	}
	return strings.Join(parts, "\x00")
}

// arrangementKind is where the objects no node places hang.
type arrangementKind int

const (
	// arrangedAfter keeps the type groups after the hierarchy, behind a divider
	// when there is a hierarchy to divide them from.
	arrangedAfter arrangementKind = iota
	// arrangedAsResources hangs them under the single application root.
	arrangedAsResources
	// arrangedUnderSubject hangs them under a root built from the subject,
	// because the document places nothing.
	arrangedUnderSubject
)

type arrangement struct {
	kind arrangementKind
	// root is the application root the Resources branch hangs under.
	root   *treeNode
	groups []typeGroup
	// subjectPane is the subject's own pane where the inventory holds it.
	subjectPane string
}

func (p *page) arrange() arrangement {
	result := arrangement{groups: p.unplacedGroups()}
	switch {
	case len(p.roots) == 1 && p.roots[0].node.Identity.ObjectType == designstate.ObjectTypeApplication:
		result.kind, result.root = arrangedAsResources, p.roots[0]
	case len(p.state.Nodes) == 0 && len(p.state.Objects) > 0:
		result.kind = arrangedUnderSubject
		if id, ok := p.paneFor(p.state.Subject); ok {
			result.subjectPane = id
			// The subject is the root row itself; listing it again in its own
			// type group would show one object twice.
			kept := result.groups[:0:0]
			for _, group := range result.groups {
				var objects []*designstate.Object
				for _, object := range group.objects {
					if objectKey(object.Identity) != objectKey(p.state.Subject) {
						objects = append(objects, object)
					}
				}
				if len(objects) > 0 {
					kept = append(kept, typeGroup{objectType: group.objectType, objects: objects})
				}
			}
			result.groups = kept
		}
	}
	return result
}

// writeTree is the left column: the tools, the hierarchy, and the type groups
// for what the hierarchy does not place, where the arrangement puts them.
func (p *page) writeTree() {
	p.Raw("<nav class=\"tree\" aria-label=\"Objects\">\n")
	p.WriteTools("Filter objects")

	p.Raw("<ul class=\"nodes\">\n")
	p.Raw("<li class=\"leaf overview\"><a href=\"#overview\" data-pane=\"overview\"><span class=\"name\">Overview</span></a></li>\n")
	if len(p.state.Objects) == 0 {
		p.Raw("<li class=\"none\">the document describes no objects</li>\n")
	}

	arranged := p.arrangement
	switch arranged.kind {
	case arrangedAsResources:
		for _, root := range p.roots {
			p.writeTreeNode(root, func() { p.writeResources(arranged.groups) })
		}
	case arrangedUnderSubject:
		p.writeSubjectRoot(arranged)
	default:
		for _, root := range p.roots {
			p.writeTreeNode(root, nil)
		}
		if len(p.roots) > 0 && len(arranged.groups) > 0 {
			p.Raw("<li class=\"divider\">Not placed in the hierarchy</li>\n")
		}
		for _, group := range arranged.groups {
			p.writeTypeGroup(group, true)
		}
	}
	p.Raw("</ul>\n</nav>\n")
}

// writeResources is the Resources branch: every object no node places, one
// folded group per type, so many variables are one row with a
// count until a reader opens them.
func (p *page) writeResources(groups []typeGroup) {
	if len(groups) == 0 {
		return
	}
	total := 0
	for _, group := range groups {
		total += len(group.objects)
	}
	p.Raw("<li class=\"branch resources\"><details open><summary title=\"" +
		p.Esc(reviewhtml.Pluralize(total, "object no node places", "objects no node places")) + "\">" +
		"<span class=\"label group-label\">Resources</span> <span class=\"counts\">" + strconv.Itoa(total) + "</span></summary>\n<ul>\n")
	for _, group := range groups {
		p.writeTypeGroup(group, false)
	}
	p.Raw("</ul>\n</details></li>\n")
}

// writeSubjectRoot is the root a document without a hierarchy gets: the
// subject, a note that says why the objects below it are grouped by type and
// not placed, and the groups, folded.
func (p *page) writeSubjectRoot(arranged arrangement) {
	identity := p.state.Subject
	title := identity.ObjectType + " " + displayName(identity)
	label := "<span class=\"type\">" + p.Esc(identity.ObjectType) + "</span> " +
		"<span class=\"name\">" + p.Esc(displayName(identity)) + "</span>"
	if target := arranged.subjectPane; target != "" {
		label = "<a href=\"#" + target + "\" data-pane=\"" + target + "\">" + label + "</a>"
	} else {
		// No object in the inventory is the subject, so the root opens no pane
		// of its own and is not a row: the Overview row above it is the one a
		// reader selects for the document as a whole.
		label = "<span class=\"label\">" + label + "</span>"
	}
	p.Raw("<li class=\"branch root\"><details open><summary title=\"" + p.Esc(title) + "\">" + label +
		" <span class=\"counts\">" + strconv.Itoa(len(p.state.Objects)) + "</span></summary>\n<ul>\n")
	carrier := "document"
	if p.state.Source.Type == designstate.SourcePackage {
		carrier = string(designstate.SourcePackage)
	}
	p.Raw("<li class=\"tree-note\">This " + carrier + " carries no hierarchy; objects are grouped by type.</li>\n")
	for _, group := range arranged.groups {
		p.writeTypeGroup(group, false)
	}
	p.Raw("</ul>\n</details></li>\n")
}

// writeTypeGroup is one object type's unplaced objects as a branch.
func (p *page) writeTypeGroup(group typeGroup, open bool) {
	state := ""
	if open {
		state = " open"
	}
	p.Raw("<li class=\"branch\"><details" + state + "><summary>" +
		"<span class=\"label\"><span class=\"type\">" + p.Esc(group.objectType) + "</span></span> " +
		"<span class=\"counts\">" + strconv.Itoa(len(group.objects)) + "</span></summary>\n<ul>\n")
	for _, object := range group.objects {
		p.writeObjectLeaf(object.Identity, false)
	}
	p.Raw("</ul>\n</details></li>\n")
}

// writeTreeNode writes one hierarchy position. Anonymous children fold into
// one group after the named ones, except a lone one with nothing named beside
// it, which the row omits and the pane states; the interleaving lost by that fold is
// drawing z-order, which the pane's document order still carries, and the
// alternative buries a page's one library component under five hundred blocks.
// after, when set, writes more rows at the end of this branch, which is where
// the Resources branch hangs under the application.
func (p *page) writeTreeNode(node *treeNode, after func()) {
	named, anonymous := splitChildren(node.children, p)
	label := p.nodeLabel(node.node)

	// A position whose whole content is one drawing object - a paragraph and
	// the one block that draws it - is a leaf: a fold that opens on a single
	// unnamed row is a click that says nothing, and the pane states the
	// drawing structure in words. Two or more stay folded, because then the
	// fold is a count worth having.
	if len(named) == 0 && len(anonymous) <= 1 && after == nil {
		p.Raw("<li class=\"leaf\" data-class=\"" + p.Esc(node.node.Identity.ObjectType) + "\">" + label + "</li>\n")
		return
	}

	count := ""
	if named := p.countNamed(node); named > 0 {
		// A branch holding only drawing structure earns no count: zero named
		// objects is not what its fold contains.
		count = " <span class=\"counts\">" + strconv.Itoa(named) + "</span>"
	}
	p.Raw("<li class=\"branch\" data-class=\"" + p.Esc(node.node.Identity.ObjectType) + "\"><details open><summary>" +
		label + count + "</summary>\n<ul>\n")
	for _, child := range named {
		p.writeTreeNode(child, nil)
	}
	if len(anonymous) > 0 {
		p.Raw("<li class=\"anon\"><details><summary>" +
			p.Esc(reviewhtml.Pluralize(len(anonymous), "drawing object", "drawing objects")) + "</summary>\n<ul>\n")
		for _, child := range anonymous {
			p.writeAnonymousNode(child)
		}
		p.Raw("</ul>\n</details></li>\n")
	}
	if after != nil {
		after()
	}
	p.Raw("</ul>\n</details></li>\n")
}

// splitChildren separates the named children from the anonymous ones. An
// anonymous node with a named descendant stays on the named side whole: hiding
// a real object inside the drawing fold would take it out of search and chips,
// and no producer writes that shape, so the check costs nothing.
func splitChildren(children []*treeNode, p *page) (named, anonymous []*treeNode) {
	for _, child := range children {
		if _, ok := p.paneFor(child.node.Identity); ok || hasNamedDescendant(child, p) {
			named = append(named, child)
			continue
		}
		anonymous = append(anonymous, child)
	}
	return named, anonymous
}

func hasNamedDescendant(node *treeNode, p *page) bool {
	for _, child := range node.children {
		if _, ok := p.paneFor(child.node.Identity); ok || hasNamedDescendant(child, p) {
			return true
		}
	}
	return false
}

// countNamed is how many design objects sit beneath a branch, which is the
// number a reader weighs a branch by; drawing structure is not counted because
// it is not what anyone is counting.
func (p *page) countNamed(node *treeNode) int {
	total := 0
	for _, child := range node.children {
		if _, ok := p.paneFor(child.node.Identity); ok {
			total++
		}
		total += p.countNamed(child)
	}
	return total
}

// nodeLabel is one row's content: a link into the object's pane where the node
// resolves to one, a muted structural label where it does not.
func (p *page) nodeLabel(node *designstate.Node) string {
	identity := node.Identity
	title := identity.ObjectType + " " + displayName(identity)
	if id, ok := p.paneFor(identity); ok {
		return "<a href=\"#" + id + "\" data-pane=\"" + id + "\" title=\"" + p.Esc(title) + "\">" +
			"<span class=\"type\">" + p.Esc(identity.ObjectType) + "</span> " +
			"<span class=\"name\">" + p.Esc(displayName(identity)) + "</span></a>"
	}
	label := "<span class=\"label\"><span class=\"type\">" + p.Esc(identity.ObjectType) + "</span> " +
		"<span class=\"name\">" + p.Esc(displayName(identity)) + "</span>"
	if kind := propertyValue(node.Properties, "component_kind"); kind != "" {
		label += " <span class=\"kind\">" + p.Esc(kind) + "</span>"
	}
	return label + "</span>"
}

// writeAnonymousNode writes one drawing row inside the fold, and its children
// beneath it, plainly: this is structure being shown, not navigated.
func (p *page) writeAnonymousNode(node *treeNode) {
	p.Raw("<li>" + p.nodeLabel(node.node))
	if len(node.children) > 0 {
		p.Raw("\n<ul>\n")
		for _, child := range node.children {
			p.writeAnonymousNode(child)
		}
		p.Raw("</ul>\n")
	}
	p.Raw("</li>\n")
}

// writeObjectLeaf is one inventory row in a type group. The group already
// names the type, so the row shows it only when asked; the title always
// carries it.
func (p *page) writeObjectLeaf(identity designstate.Identity, showType bool) {
	id, ok := p.paneFor(identity)
	if !ok {
		return
	}
	title := identity.ObjectType + " " + displayName(identity)
	p.Raw("<li class=\"leaf\" data-class=\"" + p.Esc(identity.ObjectType) + "\">" +
		"<a href=\"#" + id + "\" data-pane=\"" + id + "\" title=\"" + p.Esc(title) + "\">")
	if showType {
		p.Raw("<span class=\"type\">" + p.Esc(identity.ObjectType) + "</span> ")
	}
	p.Raw("<span class=\"name\">" + p.Esc(displayName(identity)) + "</span></a></li>\n")
}

// typeGroup is the unplaced objects of one type, in objects[] order.
type typeGroup struct {
	objectType string
	objects    []*designstate.Object
}

// unplacedGroups groups every object no node places by object type, in the
// inventory's own order, so the groups read as the flat list does.
func (p *page) unplacedGroups() []typeGroup {
	var groups []typeGroup
	for index := range p.state.Objects {
		object := &p.state.Objects[index]
		if len(p.placements[objectKey(object.Identity)]) > 0 {
			continue
		}
		objectType := object.Identity.ObjectType
		if len(groups) == 0 || groups[len(groups)-1].objectType != objectType {
			groups = append(groups, typeGroup{objectType: objectType})
		}
		groups[len(groups)-1].objects = append(groups[len(groups)-1].objects, object)
	}
	return groups
}

func propertyValue(properties []designstate.Property, name string) string {
	for _, property := range properties {
		if property.Name == name {
			return property.Value
		}
	}
	return ""
}

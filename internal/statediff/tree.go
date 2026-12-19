package statediff

import (
	"fmt"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Arranging findings the way a designer looks for them.
//
// A finding list sorted by object type and name answers "which variables
// changed" and not "what changed in this document", and the second is the
// question a reviewer brings. A repository document knows where every placed
// object sits, so the findings that have a placement are arranged under it -
// application, document, section - and the ones that have none, which is every
// variable, function, rule, font and data file, and everything in a package
// document, are grouped by object type after them.
//
// A reusable object is placed many times. It is shown once, under its first
// placement in document order, and the line says how many more there are; the
// JSON carries the first few and the count. Repeating the finding under all
// twenty documents a footer sits in would bury the one document that changed
// under nineteen that did not.
//
// This is a rendering only. The JSON findings stay a flat list, because a flat
// list with a placements member is what a consumer can query and a tree is not.

// FindingTree is the findings arranged for a human.
type FindingTree struct {
	// Placed is the hierarchy, one root per outermost path element. Empty where
	// no finding carries a placement.
	Placed []*TreeNode
	// Unplaced groups every finding without a placement by object type, in the
	// object order the flat list has.
	Unplaced []TypeGroup
}

// TreeNode is one ancestor in the hierarchy, with the findings placed directly
// beneath it and the ancestors beneath it.
type TreeNode struct {
	Element  designstate.PathElement
	Findings []PlacedFinding
	Children []*TreeNode
	// order is the smallest placement order beneath, which is what sorts
	// siblings into document order.
	order int64
}

// PlacedFinding is a finding under its first placement, with how many other
// placements it has.
type PlacedFinding struct {
	Finding Finding
	Order   int64
	// More is how many further placements the object has beyond the one it is
	// shown under.
	More int
}

// TypeGroup is the findings of one object type that no hierarchy places.
type TypeGroup struct {
	ObjectType string
	Findings   []Finding
	// Counts is the classification counts of the group, in the summary's order,
	// for the group's heading.
	Counts string
}

// ArrangeFindings builds the tree. It is deterministic: siblings sort by
// document order and then by name, findings within a node by their order.
func ArrangeFindings(findings []Finding) FindingTree {
	tree := FindingTree{}
	roots := map[string]*TreeNode{}
	var rootOrder []string
	byType := map[string]*TypeGroup{}
	var typeOrder []string

	for _, finding := range findings {
		if finding.Placements == nil || len(finding.Placements.Paths) == 0 {
			key := finding.ObjectType
			group, ok := byType[key]
			if !ok {
				group = &TypeGroup{ObjectType: key}
				byType[key] = group
				typeOrder = append(typeOrder, key)
			}
			group.Findings = append(group.Findings, finding)
			continue
		}
		first := finding.Placements.Paths[0]
		placed := PlacedFinding{Finding: finding, Order: first.Order, More: finding.Placements.Count - 1}
		if len(first.Path) == 0 {
			// Placed at the root of the document, which only the application is.
			// Group it under itself so it still renders in the tree.
			first.Path = []designstate.PathElement{{ObjectType: finding.ObjectType, Name: finding.Name, OI: finding.OI}}
		}
		key := elementKey(first.Path[0])
		node, ok := roots[key]
		if !ok {
			node = &TreeNode{Element: first.Path[0], order: first.Order}
			roots[key] = node
			rootOrder = append(rootOrder, key)
		}
		node.place(first.Path[1:], placed)
	}

	for _, key := range rootOrder {
		tree.Placed = append(tree.Placed, roots[key])
	}
	sortNodes(tree.Placed)
	for _, key := range typeOrder {
		group := byType[key]
		group.Counts = groupCounts(group.Findings)
		tree.Unplaced = append(tree.Unplaced, *group)
	}
	return tree
}

func (node *TreeNode) place(path []designstate.PathElement, placed PlacedFinding) {
	if placed.Order < node.order {
		node.order = placed.Order
	}
	if len(path) == 0 {
		node.Findings = append(node.Findings, placed)
		return
	}
	key := elementKey(path[0])
	for _, child := range node.Children {
		if elementKey(child.Element) == key {
			child.place(path[1:], placed)
			return
		}
	}
	child := &TreeNode{Element: path[0], order: placed.Order}
	node.Children = append(node.Children, child)
	child.place(path[1:], placed)
}

func sortNodes(nodes []*TreeNode) {
	sort.SliceStable(nodes, func(first, second int) bool {
		if nodes[first].order != nodes[second].order {
			return nodes[first].order < nodes[second].order
		}
		return elementKey(nodes[first].Element) < elementKey(nodes[second].Element)
	})
	for _, node := range nodes {
		sort.SliceStable(node.Findings, func(first, second int) bool {
			if node.Findings[first].Order != node.Findings[second].Order {
				return node.Findings[first].Order < node.Findings[second].Order
			}
			return findingLess(node.Findings[first].Finding, node.Findings[second].Finding)
		})
		sortNodes(node.Children)
	}
}

func findingLess(left, right Finding) bool {
	if left.ObjectType != right.ObjectType {
		return left.ObjectType < right.ObjectType
	}
	if left.Name != right.Name {
		return left.Name < right.Name
	}
	return left.OI < right.OI
}

// elementKey identifies one path element. The id is part of it where there is
// one, so two same-named sections under one document stay two nodes.
func elementKey(element designstate.PathElement) string {
	key := element.ObjectType + ":" + element.Name
	if element.OI != 0 {
		key += fmt.Sprintf("#%d", element.OI)
	}
	if element.Seq != 0 {
		key += fmt.Sprintf("/%d", element.Seq)
	}
	return key
}

// ElementText spells one ancestor, for example `document Example_Doc`.
func ElementText(element designstate.PathElement) string {
	return element.ObjectType + " " + element.Name
}

// PlacementText spells a finding's first placement as a breadcrumb, with the
// count of further placements: "application A > document B > section C (+19
// more placements)".
func PlacementText(placements *Placements) string {
	if placements == nil || len(placements.Paths) == 0 {
		return ""
	}
	parts := make([]string, 0, len(placements.Paths[0].Path))
	for _, element := range placements.Paths[0].Path {
		parts = append(parts, ElementText(element))
	}
	text := strings.Join(parts, " > ")
	if more := placements.Count - 1; more > 0 {
		text += fmt.Sprintf(" (+%s)", pluralize(more, "more placement", "more placements"))
	}
	return text
}

// groupCounts spells a group's classifications: "5 added, 1 content-changed".
func groupCounts(findings []Finding) string {
	counts := map[string]int{}
	for _, finding := range findings {
		counts[finding.Classification]++
	}
	var parts []string
	for _, classification := range []string{Added, Removed, Moved, ContentChanged, PropertyChanged, Unchanged, NotComparable} {
		if counts[classification] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[classification], classification))
		}
	}
	return strings.Join(parts, ", ")
}

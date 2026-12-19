package catalog

import "testing"

func TestComponentReferenceListsMatchCatalogAndAreDetached(t *testing.T) {
	lists := ComponentReferenceLists()
	if len(lists) == 0 {
		t.Fatal("missing component reference declarations")
	}
	component, _ := Current().Table("COMPONENT")
	seen := map[string]bool{}
	for _, list := range lists {
		if _, ok := component.Column(list.Pointer); !ok || seen[list.Pointer] {
			t.Fatalf("unknown or duplicate pointer %s", list.Pointer)
		}
		seen[list.Pointer] = true
		table, ok := Current().Table(list.Table)
		if !ok {
			t.Fatalf("unknown list table %s", list.Table)
		}
		for _, name := range list.Columns {
			if _, ok := table.Column(name); !ok {
				t.Fatalf("unknown %s.%s", list.Table, name)
			}
		}
	}
	lists[0].Pointer, lists[0].Columns[0] = "changed", "changed"
	fresh := ComponentReferenceLists()
	if fresh[0].Pointer == "changed" || fresh[0].Columns[0] == "changed" {
		t.Fatal("caller mutated the registry")
	}
}

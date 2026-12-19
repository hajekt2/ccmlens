package exstream

import "testing"

func TestContentTreeSectionComponentRefsIncludesNestedSections(t *testing.T) {
	t.Parallel()
	sections := []DocumentSection{{
		ComponentRefs: []ComponentRef{{ParagraphOI: 10, Seq: 1}},
		Sections: []DocumentSection{{
			ComponentRefs: []ComponentRef{{ParagraphOI: 20, Seq: 2}},
		}},
	}}

	got := contentTreeSectionComponentRefs(sections)
	if len(got) != 2 {
		t.Fatalf("component refs = %d, want 2", len(got))
	}
	if got[0].ParagraphOI != 10 || got[0].Seq != 1 {
		t.Fatalf("top-level component ref = %+v", got[0])
	}
	if got[1].ParagraphOI != 20 || got[1].Seq != 2 {
		t.Fatalf("nested component ref = %+v", got[1])
	}
}

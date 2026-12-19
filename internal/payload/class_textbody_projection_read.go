package payload

func projectTextRevision(revision *codecValue, t *TextRecord) {
	t.HasRevisionMarker = true
	t.RevisionMarker = revision.u32("RevisionMarker")
	t.RevisionMode = revision.u32("RevisionMode")
	t.RevisionReferenceValues = projectWordList(revision, "RevisionReferenceValues")
	if manager := revision.field("RevisionList"); manager != nil {
		t.RevisionList = projectRevisionList(manager)
	}
	// The block body is copied from the stored payload, so the record does not
	// keep the whole payload reachable.
	t.RevisionBlock = append([]byte(nil), revision.resource...)
}

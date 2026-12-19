package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (s Store) readReferenceHeaders(ctx context.Context, table string, ids []int64) ([]designmodel.ReferenceHeader, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("reference headers require the shared read model")
	}
	mode := designmodel.ModeLatest
	if s.approvedOnly() {
		mode = designmodel.ModeApproved
	}
	rows, _, err := s.readModel.ReferenceHeaders(ctx, table, ids, mode)
	return rows, err
}

// Reference scalar text is raw, unlike description presentation: a name
// containing only spaces remains stored text, not an invented absence.
func referenceFieldText(value rowstore.Value) string {
	if value.IsNull() {
		return ""
	}
	if text, ok := value.Text(); ok {
		return text
	}
	return value.ReadText()
}

// storedText turns a projected row's transport values into the text the one
// lifecycle rule reads, so a header and a whole row answer that question the
// same way.
func storedText(fields rowstore.Row) map[string]string {
	row := map[string]string{}
	for field, value := range fields {
		row[field] = referenceFieldText(value)
	}
	return row
}

// stateFromFolderLink states the Trashcan state of a row whose table stores no
// lifecycle code: such a row is in the Trashcan when its FOLDER_OI is the
// Trashcan folder. The one lifecycle rule answers the question, so a projected
// header says what a whole row of the same table says, and a row sitting in an
// ordinary folder states nothing.
func stateFromFolderLink(object *ObjectRef, table string, fields rowstore.Row) {
	if status, label, settled := settledRowStatus(table, storedText(fields)); settled {
		object.Status, object.StatusLabel = status, label
	}
}

func referenceObjectRef(header designmodel.ReferenceHeader, table, kind, role string) ObjectRef {
	if kind == "application" {
		app := designmodel.InterpretApplication(header.Fields)
		item := ObjectRef{Role: role, DXFElement: objectRefDXFElement(kind), DXFReference: objectRefDXFReference(kind), OI: header.OI, Name: app.Text("NAME"), Version: app.Integer("VERSION"), ApprovedVersionMissing: header.ApprovedVersionMissing}
		item.DisplayVersion = displayVersion(item.Version)
		if strings.TrimSpace(app.Text("VERSION_STATUS")) != "" {
			item.Status = app.Integer("VERSION_STATUS")
			item.StatusLabel = VersionStatusLabel(item.Status)
		}
		return item
	}
	row := storedText(header.Fields)
	// A face without a stored point size is aliased to NAME, so no fabricated
	// zero-sized font is rendered in that older schema.
	if _, named := row["NAME"]; !named {
		if face, ok := row["FACENAME"]; ok {
			if _, sized := row["POINTSIZE2X"]; !sized {
				row["NAME"] = face
			}
		}
	}
	item := ObjectRef{Role: role, DXFElement: objectRefDXFElement(kind), DXFReference: objectRefDXFReference(kind), OI: header.OI, Name: objectRefName(row), Version: parseInt(row["VERSION"]), ApprovedVersionMissing: header.ApprovedVersionMissing}
	item.DisplayVersion = displayVersion(item.Version)
	// A reference names the row's lifecycle state by the one rule every other
	// surface uses (rowStatus above): a stored code keeps its label, and a
	// versionless table that carries VERSION_STATUS but holds no code - the
	// repository's one named flow - publishes the unrecorded label `unknown`,
	// which is the label `object list` lists that flow under. A reference
	// asks the question of a projection rather than of a whole row, so where the
	// absence proves nothing it publishes no label at all: a table without the
	// column, or a versioned row the read left the column out of, cannot show an
	// approval state here, and an invented WIP would claim one.
	if status, label, settled := settledRowStatus(table, row); settled {
		item.Status = status
		item.StatusLabel = label
	}
	return item
}

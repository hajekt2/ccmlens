package exstream

import (
	"context"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// graphObjects reads one of an application's direct object lists.
//
// One body, every dialect: the relation rows, then the version each target
// means, then those rows by identity. See latest_versions.go.
func (s Store) graphObjects(ctx context.Context, relationTable, targetTable string, app ApplicationVersion, mode string) ([]GraphObject, error) {
	kind := graphObjectKindForTable(targetTable)
	rows, err := s.applicationReferenceRows(ctx, rowstore.ApplicationReferenceRead{Table: relationTable, OI: app.OI, Version: app.Version, Graph: true})
	if err != nil {
		return nil, err
	}
	var items []GraphObject
	for _, row := range rows {
		item := graphObjectWithDXF(kind)
		item.Seq, item.RefOI = row.Integer("SEQ_NUM"), row.Integer("REF_OI")
		items = append(items, item)
	}

	refOIs := make([]int64, 0, len(items))
	for _, item := range items {
		refOIs = append(refOIs, item.RefOI)
	}
	targets, err := s.graphObjectTargets(ctx, targetTable, refOIs, mode)
	if err != nil {
		return items, err
	}
	for i := range items {
		target := targets[items[i].RefOI]
		items[i].OI = target.OI
		items[i].Version = target.Version
		items[i].DisplayVersion = displayVersion(items[i].Version)
		items[i].Name = target.Name
		items[i].Status = target.Status
		items[i].StatusLabel = VersionStatusLabel(items[i].Status)
		items[i].CheckoutStatus = target.CheckoutStatus
		items[i].CheckoutUser = target.CheckoutUser
	}
	return items, nil
}

// graphObjectTargets reads the rows a batch of graph references names, at the
// version the mode selects. A target table without a CHECKOUTSTATUS or
// CHECKOUTUSER column is read without them rather than failing the whole read,
// which is the same tolerance the per-row lookup had.
func (s Store) graphObjectTargets(ctx context.Context, table string, ois []int64, mode string) (map[int64]graphObjectTarget, error) {
	result := map[int64]graphObjectTarget{}
	versions, err := s.latestVersions(ctx, table, ois, mode)
	if err != nil {
		return result, err
	}
	columnSet, err := s.tableColumnSet(ctx, table)
	if err != nil {
		return result, err
	}
	selects := []string{"OI", "VERSION", "NAME", "VERSION_STATUS"}
	for _, column := range []string{"CHECKOUTSTATUS", "CHECKOUTUSER"} {
		if columnSet[column] {
			selects = append(selects, column)
		}
	}
	if strings.EqualFold(table, "APPLICATION") {
		var owners []objectVersion
		for oi, version := range versions {
			owners = append(owners, objectVersion{OI: oi, Version: version})
		}
		apps, err := s.applicationRows(ctx, selects, owners)
		if err != nil {
			return result, err
		}
		for _, app := range apps {
			result[app.Integer("OI")] = graphObjectTarget{OI: app.Integer("OI"), Version: app.Integer("VERSION"), Name: app.Text("NAME"), Status: app.Integer("VERSION_STATUS"), CheckoutStatus: app.Text("CHECKOUTSTATUS"), CheckoutUser: app.Text("CHECKOUTUSER")}
		}
		return result, nil
	}
	rows, err := s.rowsByObjectVersion(ctx, table, strings.Join(selects, ", "), versions)
	if err != nil {
		return result, err
	}
	for oi, row := range rows {
		result[oi] = graphObjectTarget{
			OI:             parseInt(row["OI"]),
			Version:        parseInt(row["VERSION"]),
			Name:           row["NAME"],
			Status:         parseInt(row["VERSION_STATUS"]),
			CheckoutStatus: row["CHECKOUTSTATUS"],
			CheckoutUser:   row["CHECKOUTUSER"],
		}
	}
	return result, nil
}

func graphObjectWithDXF(kind string) GraphObject {
	return GraphObject{
		DXFElement:   objectRefDXFElement(kind),
		DXFReference: objectRefDXFReference(kind),
	}
}

func graphObjectKindForTable(table string) string {
	switch strings.ToUpper(strings.TrimSpace(table)) {
	case "DOCUMENT":
		return "document"
	case "E_VARIABLE":
		return "variable"
	case "EX_DATAFILE":
		return "data_file"
	case "OUTPUT_QUEUE":
		return "output_queue"
	case "STYLE_SHEET":
		return "style_sheet"
	case "E_PAPERTYPE":
		return "paper_type"
	case "CAMPAIGN":
		return "campaign"
	case "APPLICATION":
		return "application"
	default:
		return ""
	}
}

func (s Store) enrichDocumentGraphObjects(ctx context.Context, items []GraphObject) error {
	for i := range items {
		pageCount, _, err := s.readModel.CountDocumentPlacements(ctx, "DOCUMENT_X_MESSAGE", items[i].OI, items[i].Version)
		if err != nil {
			return err
		}
		items[i].PageCount = pageCount
		sectionCount, _, err := s.readModel.CountDocumentPlacements(ctx, "DOCUMENT_X_SECTION", items[i].OI, items[i].Version)
		if err != nil {
			return err
		}
		items[i].SectionCount = sectionCount
	}
	return nil
}

func (s Store) enrichOutputQueueGraphObjects(ctx context.Context, items []GraphObject) error {
	printerNames := map[int64]string{}
	for i := range items {
		queueRows, err := s.projectedExactRows(ctx, "OI,VERSION,PRINTER_OI", []objectVersion{{OI: items[i].OI, Version: items[i].Version}}, s.outputQueueRows)
		printerOI := queueRows[objectVersionKey(items[i].OI, items[i].Version)]["PRINTER_OI"]
		if err != nil {
			return err
		}
		items[i].PrinterOI = printerOI
		oi := parseInt(printerOI)
		if oi == 0 {
			continue
		}
		if name, ok := printerNames[oi]; ok {
			items[i].PrinterName = name
			continue
		}
		name, err := s.lookupNameByOI(ctx, "OUTDEV", oi)
		if err != nil {
			return err
		}
		printerNames[oi] = name
		items[i].PrinterName = name
	}
	return nil
}

func (s Store) enrichDataFileGraphObjects(ctx context.Context, items []GraphObject) error {
	for i := range items {
		formatCode, err := s.readModel.DataFileFormat(ctx, items[i].OI, items[i].Version)
		if err != nil {
			return err
		}
		items[i].FileFormatCode = formatCode
		items[i].FileFormat = dataFileEnumLabel("FILEFORMAT", formatCode)

		var layoutTable string
		if strings.EqualFold(items[i].FileFormat, "xml") || strings.TrimSpace(formatCode) == "10" {
			layoutTable = "XMLLAYOUT"
		} else {
			layoutTable = "DATAAREA"
		}
		count, err := s.countLayoutRows(ctx, layoutTable, items[i].OI, items[i].Version)
		if err != nil {
			return err
		}
		items[i].LayoutRows = int64(count)
	}
	return nil
}

type graphObjectTarget struct {
	OI             int64
	Version        int64
	Name           string
	Status         int64
	CheckoutStatus string
	CheckoutUser   string
}

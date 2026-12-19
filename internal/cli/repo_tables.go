package cli

import (
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
)

func variableSearchTable(value exstream.VariableSearchResult) output.Table {
	rows := make([][]string, 0, len(value.Matches))
	for _, item := range value.Matches {
		rows = append(rows, []string{
			item.Name,
			intString(item.OI),
			displayVersionString(item.DisplayVersion, item.Version),
			item.StatusLabel,
			intString(item.Status),
		})
	}
	return output.Table{
		Columns: []string{"NAME", "OI", "VERSION", "STATUS", "STATUS_CODE"},
		Rows:    rows,
	}
}

func graphObjectValue(item exstream.GraphObject) string {
	parts := []string{}
	if item.DXFElement != "" {
		parts = append(parts, "dxf_element="+item.DXFElement)
	}
	if item.DXFReference != "" {
		parts = append(parts, "dxf_reference="+item.DXFReference)
	}
	if item.PageCount != 0 {
		parts = append(parts, "pages="+intString(item.PageCount))
	}
	if item.SectionCount != 0 {
		parts = append(parts, "sections="+intString(item.SectionCount))
	}
	if item.PrinterOI != "" {
		parts = append(parts, "printer="+refNameValue(item.PrinterName, item.PrinterOI))
	}
	if item.FileFormat != "" {
		parts = append(parts, "format="+displayCodeLabel(item.FileFormatCode, item.FileFormat))
	}
	if item.LayoutRows != 0 {
		parts = append(parts, "layout_rows="+intString(item.LayoutRows))
	}
	return strings.Join(parts, "; ")
}

func paragraphName(item exstream.SectionParagraph) string {
	if item.Name != "" {
		return item.Name
	}
	return "<paragraph>"
}

func repoInspectTable(value exstream.RepositoryInspection) output.Table {
	rows := make([][]string, 0, len(value.CoreTables)+1)
	rows = append(rows, []string{"REPOSITORY_VERSION", "", value.RepositoryVersion, "", value.VersionStatus})
	for _, item := range value.CoreTables {
		rows = append(rows, []string{item.Name, boolString(item.Exists), intString(item.Rows), intString(int64(item.Columns)), ""})
	}
	return output.Table{
		Columns: []string{"TABLE_OR_ITEM", "EXISTS", "ROWS_OR_VERSION", "COLUMNS", "VERSION_STATUS"},
		Rows:    rows,
	}
}

func repoCoverageTable(value exstream.RepositoryCoverage) output.Table {
	rows := make([][]string, 0, len(value.ObjectTables)+len(value.RelationTables)+len(value.ComponentTypes))
	for _, item := range value.ObjectTables {
		rows = append(rows, []string{"object", item.Kind, item.Table, boolString(item.Exists), strconv.FormatInt(item.Rows, 10), strconv.Itoa(item.Columns), item.Population, ""})
	}
	for _, item := range value.RelationTables {
		label := ""
		if item.Evidence != nil {
			label = string(item.Evidence.Status) + "; " + item.Evidence.Surface
		}
		rows = append(rows, []string{"relation", item.Kind, item.Table, boolString(item.Exists), strconv.FormatInt(item.Rows, 10), strconv.Itoa(item.Columns), item.Population, label})
	}
	for _, item := range value.ComponentTypes {
		rows = append(rows, []string{"component_type", item.Code, "COMPONENT", boolString(true), strconv.FormatInt(item.Rows, 10), "", item.Label})
	}
	return output.Table{
		Columns: []string{"GROUP", "KIND_OR_CODE", "TABLE", "EXISTS", "ROWS", "COLUMNS", "POPULATION", "LABEL"},
		Rows:    rows,
	}
}

func repoCompatibilityTable(value exstream.RepositoryCompatibility) output.Table {
	rows := [][]string{{"version", value.VersionStatus, value.RepositoryVersion, value.SupportedRepositoryVersion, value.Assessment}}
	for _, item := range value.MissingRegisteredTables {
		rows = append(rows, []string{"missing-table", item.Group, item.Table, item.Kind, ""})
	}
	for _, item := range value.MissingRequiredColumns {
		rows = append(rows, []string{"missing-column", "", item.Table, item.Column, ""})
	}
	for _, item := range value.UnexpectedPopulatedTables {
		rows = append(rows, []string{"unexpected-populated-table", item.Classification, item.Table, strconv.FormatInt(item.Rows, 10), item.Rationale})
	}
	for _, item := range value.ClassifiedBoundaries {
		rows = append(rows, []string{"classified-boundary", item.Classification, item.Table, strconv.FormatInt(item.Rows, 10), item.Rationale})
	}
	return output.Table{Columns: []string{"FINDING", "STATUS_OR_GROUP", "TABLE_OR_OBSERVED", "DETAIL_OR_SUPPORTED", "RATIONALE_OR_ASSESSMENT"}, Rows: rows}
}

func repoContentPayloadsTable(value exstream.ContentPayloadInventory) output.Table {
	rows := make([][]string, 0, len(value.Tables))
	for _, item := range value.Tables {
		rows = append(rows, []string{
			item.Table,
			boolString(item.Exists),
			strconv.FormatInt(item.Rows, 10),
			strconv.FormatInt(item.ContentRows, 10),
			strconv.FormatInt(item.EmptyContentRows, 10),
			strconv.FormatInt(item.TotalBytes, 10),
			strconv.FormatInt(item.MaxBytes, 10),
		})
	}
	return output.Table{
		Columns: []string{"TABLE", "EXISTS", "ROWS", "CONTENT_ROWS", "EMPTY_CONTENT_ROWS", "TOTAL_BYTES", "MAX_BYTES"},
		Rows:    rows,
	}
}

func repoAssetsTable(value exstream.AssetInventory) output.Table {
	rows := make([][]string, 0)
	for _, table := range value.Tables {
		rows = append(rows, []string{
			"summary", table.Kind, table.Table, "", "", "", "", "",
			strconv.FormatInt(table.Summary.PayloadRows, 10),
			strconv.FormatInt(table.Summary.TotalBytes, 10),
			strconv.FormatInt(table.Summary.UniqueHashes, 10),
			strconv.FormatInt(table.Summary.DuplicateGroups, 10),
			strconv.FormatInt(table.Summary.DuplicateRows, 10),
		})
		for _, asset := range table.Assets {
			name, componentType, status := "", "", ""
			if asset.LibraryComponent != nil {
				name = asset.LibraryComponent.Name
				if asset.LibraryComponent.ComponentType != nil {
					componentType = strconv.FormatInt(*asset.LibraryComponent.ComponentType, 10)
				}
				status = asset.LibraryComponent.StatusLabel
			}
			dimensions := ""
			if asset.Width != 0 || asset.Height != 0 {
				dimensions = strconv.FormatInt(asset.Width, 10) + "x" + strconv.FormatInt(asset.Height, 10)
			}
			rows = append(rows, []string{
				"asset", asset.Kind, asset.Table, strconv.FormatInt(asset.OI, 10), asset.DisplayVersion,
				name, componentType, status, strconv.FormatInt(asset.Bytes, 10), asset.SHA256,
				asset.MediaType, dimensions, asset.MetadataStatus,
			})
		}
	}
	return output.Table{
		Columns: []string{"ROW", "KIND", "TABLE", "OI", "VERSION", "NAME", "COMPONENT_TYPE", "STATUS", "BYTES", "SHA256", "MEDIA_TYPE", "DIMENSIONS", "METADATA_STATUS"},
		Rows:    rows,
	}
}

func repoAssetExtractionTable(value exstream.AssetExtraction) output.Table {
	return output.Table{
		Columns: []string{"KIND", "TABLE", "OI", "VERSION", "OUTPUT_PATH", "BYTES", "SHA256", "MEDIA_TYPE", "METADATA_STATUS"},
		Rows: [][]string{{
			value.Asset.Kind,
			value.Asset.Table,
			strconv.FormatInt(value.Asset.OI, 10),
			value.Asset.DisplayVersion,
			value.OutputPath,
			strconv.FormatInt(value.BytesWritten, 10),
			value.Asset.SHA256,
			value.Asset.MediaType,
			value.Asset.MetadataStatus,
		}},
	}
}

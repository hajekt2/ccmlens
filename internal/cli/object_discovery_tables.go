package cli

import (
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
)

func objectSummaryTable(items []exstream.ObjectSummary) output.Table {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		version, statusLabel, statusCode := "", "", ""
		if item.HasVersion {
			version = item.DisplayVersion
			if version == "" && item.Version != nil {
				version = intString(*item.Version)
			}
		}
		if item.HasStatus {
			statusLabel = item.StatusLabel
			if item.Status != nil {
				statusCode = countString(*item.Status)
			}
		}
		rows = append(rows, []string{item.Kind, item.Name, intString(item.OI), version, statusLabel, statusCode, item.DescribeCommand})
	}
	return output.Table{Columns: []string{"KIND", "NAME", "OI", "VERSION", "STATUS", "STATUS_CODE", "DESCRIBE_COMMAND"}, Rows: rows}
}

func objectKindsTable(items []objectDiscoveryFamily) output.Table {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{item.Kind, item.Table, string(item.classification), item.describe})
	}
	return output.Table{Columns: []string{"KIND", "TABLE", "CLASSIFICATION", "DESCRIBE_COMMAND"}, Rows: rows}
}

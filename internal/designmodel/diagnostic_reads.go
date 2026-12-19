package designmodel

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (model *Model) diagnosticReader() (rowstore.DiagnosticReader, error) {
	if model == nil || model.store == nil {
		return nil, fmt.Errorf("read adapter cannot project repository diagnostics")
	}
	return model.store, nil
}

func (model *Model) VisitAssets(ctx context.Context, request rowstore.AssetRead, visit func(ScalarReadRow) error) error {
	if visit == nil {
		return fmt.Errorf("asset visitor is required")
	}
	reader, err := model.diagnosticReader()
	if err != nil {
		return err
	}
	_, err = reader.VisitAssets(ctx, request, func(row rowstore.Row) error { return visit(ScalarReadRow{fields: row}) })
	return err
}

func (model *Model) VisitEvents(ctx context.Context, request rowstore.EventRead, visit func(ScalarReadRow) error) error {
	if visit == nil {
		return fmt.Errorf("event visitor is required")
	}
	reader, err := model.diagnosticReader()
	if err != nil {
		return err
	}
	_, err = reader.VisitEvents(ctx, request, func(row rowstore.Row) error { return visit(ScalarReadRow{fields: row}) })
	return err
}

func (model *Model) EncodingRows(ctx context.Context, table string, oi int64) ([]ScalarReadRow, error) {
	reader, err := model.diagnosticReader()
	if err != nil {
		return nil, err
	}
	rows, _, err := reader.ReadEncoding(ctx, table, oi)
	return componentScalarRows(rows), err
}

func (model *Model) PayloadProfile(ctx context.Context, table string) ([]ScalarReadRow, error) {
	reader, err := model.diagnosticReader()
	if err != nil {
		return nil, err
	}
	rows, _, err := reader.ReadPayloadProfile(ctx, table)
	return componentScalarRows(rows), err
}

func (model *Model) CountDiagnosticRows(ctx context.Context, table string) (int64, error) {
	reader, err := model.diagnosticReader()
	if err != nil {
		return 0, err
	}
	n, _, err := reader.CountDiagnosticRows(ctx, table)
	return n, err
}

func (model *Model) DataFileFormat(ctx context.Context, oi, version int64) (string, error) {
	reader, err := model.diagnosticReader()
	if err != nil {
		return "", err
	}
	rows, _, err := reader.ReadDataFileFormat(ctx, oi, version)
	if err != nil || len(rows) == 0 {
		return "", err
	}
	return ScalarReadRow{fields: rows[0]}.Text("FILEFORMAT"), nil
}

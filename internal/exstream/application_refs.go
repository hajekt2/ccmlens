package exstream

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (s Store) resolveOIs(ctx context.Context, kind, table string, ois []int64) ([]ObjectRef, error) {
	uniqueOIs := uniqueInt64s(ois)
	if err := s.prefetchObjectRefs(ctx, kind, table, uniqueOIs); err != nil {
		return nil, err
	}
	var result []ObjectRef
	for _, oi := range uniqueOIs {
		item, err := s.lookupObjectRef(ctx, kind, table, kind, oi)
		if err != nil {
			return nil, err
		}
		if item.OI == 0 {
			item = ObjectRef{Role: kind, DXFElement: objectRefDXFElement(kind), DXFReference: objectRefDXFReference(kind), OI: oi}
		}
		result = append(result, item)
	}
	return result, nil
}

func (s Store) selectApplication(ctx context.Context, name, mode string) (ApplicationVersion, error) {
	app, err := s.readApplication(ctx, name, mode, false)
	if err != nil {
		return ApplicationVersion{}, err
	}
	item := projectApplicationVersion(*app)
	apps := s.withFolderPaths(ctx, []ApplicationVersion{item})
	if len(apps) == 1 {
		return apps[0], nil
	}
	return item, nil
}

func (s Store) selectApplicationProperties(ctx context.Context, name, mode string) (ApplicationProperties, error) {
	app, err := s.readApplication(ctx, name, mode, true)
	if err != nil {
		return ApplicationProperties{}, err
	}
	item := projectApplicationProperties(*app)
	// APPLICATION.TC_PREVIEW_PNTR_OI is registered at OUTDEV, not OUTPUT_QUEUE,
	// so the number names an output device that merely shares a queue's number.
	if oi := app.Integer("TC_PREVIEW_PNTR_OI"); oi != 0 {
		item.TCPreviewPointer, err = s.optionalObjectRef(ctx, "output_device", "OUTDEV", "tc_preview_pointer", oi)
		if err != nil {
			return item, err
		}
		if item.TCPreviewPointer != nil {
			item.TCPreviewPointerName = item.TCPreviewPointer.Name
		}
	}
	apps := s.withFolderPaths(ctx, []ApplicationVersion{item.ApplicationVersion})
	if len(apps) == 1 {
		item.ApplicationVersion = apps[0]
	}
	return item, nil
}

func (s Store) localeName(ctx context.Context, oiValue string) (string, error) {
	oi := parseInt(oiValue)
	if oi == 0 {
		return "", nil
	}
	for _, table := range []string{"REGIONAL_SETTINGS", "E_LANGUAGE"} {
		exists, err := s.tableExists(ctx, table)
		if err != nil {
			return "", err
		}
		if !exists {
			continue
		}
		if s.readModel == nil {
			return "", fmt.Errorf("language locale reads require the shared read model")
		}
		row, _, err := s.readModel.LocaleName(ctx, table, oi)
		if err != nil {
			return "", err
		}
		if name, _ := row["NAME"].(string); name != "" {
			return name, nil
		}
	}
	return "", nil
}

// applicationVariables reads the variables an application lists on itself.
//
// One body, every dialect. It reads the relation rows, settles which version of
// each variable it means, and reads those rows by identity - three bounded
// queries on every dialect. See latest_versions.go for why the version
// question is asked separately rather than inside the read.
func (s Store) applicationVariables(ctx context.Context, app ApplicationVersion, mode string) ([]ApplicationVariable, error) {
	rows, err := s.applicationReferenceRows(ctx, rowstore.ApplicationReferenceRead{Table: "APPL_X_VARIABLE", OI: app.OI, Version: app.Version})
	if err != nil {
		return nil, err
	}
	var items []ApplicationVariable
	for _, row := range rows {
		item := applicationVariableWithDXF()
		item.Seq, item.RefOI = row.Integer("SEQ_NUM"), row.Integer("REF_OI")
		items = append(items, item)
	}

	refOIs := make([]int64, 0, len(items))
	for _, item := range items {
		refOIs = append(refOIs, item.RefOI)
	}
	targets, err := s.applicationVariableTargets(ctx, refOIs, mode)
	if err != nil {
		return items, err
	}

	folders, _ := s.folders(ctx)
	for i := range items {
		target := targets[items[i].RefOI]
		items[i].OI = target.OI
		items[i].Version = target.Version
		items[i].DisplayVersion = displayVersion(items[i].Version)
		items[i].Name = target.Name
		items[i].Status = target.Status
		items[i].StatusLabel = VersionStatusLabel(items[i].Status)
		items[i].FolderOI = target.FolderOI
		if folder := parseInt(items[i].FolderOI); folder != 0 && len(folders) > 0 {
			items[i].FolderPath = resolveFolderPath(folders, folder)
			items[i].Folder = folderObjectRef(folders, folder)
		}
		items[i].CalculationCode = target.CalculationCode
		items[i].Calculation = variableEnumLabel("VALCALCMETHOD", target.CalculationCode)
		items[i].ComputeTimeCode = target.ComputeTimeCode
		items[i].ComputeTime = variableEnumLabel("COMPUTETIME", target.ComputeTimeCode)
		items[i].PostSortCode = target.PostSortCode
		items[i].PostSort = variableEnumLabel("COMPTIME_POSTSORT", target.PostSortCode)
	}
	return items, nil
}

// applicationVariableTargets reads the settings rows behind a batch of variable
// references, at the version the mode selects.
func (s Store) applicationVariableTargets(ctx context.Context, ois []int64, mode string) (map[int64]applicationVariableTarget, error) {
	result := map[int64]applicationVariableTarget{}
	versions, err := s.latestVersions(ctx, "E_VARIABLE", ois, mode)
	if err != nil {
		return result, err
	}
	var owners []objectVersion
	for oi, version := range versions {
		if oi != 0 && version != 0 {
			owners = append(owners, objectVersion{OI: oi, Version: version})
		}
	}
	sortObjectVersions(owners)
	for start := 0; start < len(owners); start += s.batchSize() {
		var pairs [][2]int64
		for _, owner := range owners[start:min(start+s.batchSize(), len(owners))] {
			pairs = append(pairs, [2]int64{owner.OI, owner.Version})
		}
		rows, err := s.applicationReferenceRows(ctx, rowstore.ApplicationReferenceRead{Table: "E_VARIABLE", Pairs: pairs})
		if err != nil {
			return result, err
		}
		for _, row := range rows {
			oi := row.Integer("OI")
			if _, held := result[oi]; held {
				continue
			}
			result[oi] = applicationVariableTarget{
				OI: oi, Version: row.Integer("VERSION"), Name: row.Text("NAME"), Status: row.Integer("VERSION_STATUS"),
				FolderOI: row.Text("FOLDER_OI"), CalculationCode: row.Text("VALCALCMETHOD"), ComputeTimeCode: row.Text("COMPUTETIME"), PostSortCode: row.Text("COMPTIME_POSTSORT"),
			}
		}
	}

	return result, nil
}

func applicationVariableWithDXF() ApplicationVariable {
	return ApplicationVariable{
		DXFElement:   objectRefDXFElement("variable"),
		DXFReference: objectRefDXFReference("variable"),
	}
}

type applicationVariableTarget struct {
	OI              int64
	Version         int64
	Name            string
	Status          int64
	FolderOI        string
	CalculationCode string
	ComputeTimeCode string
	PostSortCode    string
}

// applicationViewRefs reads one application's design views: the interactive
// view set (APPL_X_EMPDESIGN) or the author view set (APPL_X_COMDESPREV).
//
// REF_OI of both tables is registered at CONTAINER_LABEL and OUTPUT_OI at OUTDEV,
// so a view names a container design and the output device its preview is sent
// to. Those numbers are not a page, a page template or an output queue: the two
// identity spaces share numbers, and reading one as the other publishes an
// unrelated object. `includePreviewType` only says whether the table carries the
// PREVIEW_TYPE column; it does not change what the reference names.
func (s Store) applicationViewRefs(ctx context.Context, table string, app ApplicationVersion, mode string, includePreviewType bool) ([]ApplicationViewRef, error) {
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return nil, err
	}
	role := "interactive_view"
	if includePreviewType {
		role = "author_view"
	}
	rows, err := s.applicationReferenceRows(ctx, rowstore.ApplicationReferenceRead{Table: table, OI: app.OI, Version: app.Version})
	if err != nil {
		return nil, err
	}
	items := projectApplicationViews(rows)

	for i := range items {
		items[i].Role = role
		items[i].TargetKind = "container_label"
		items[i].TargetTable = "CONTAINER_LABEL"
		items[i].DXFElement = objectRefDXFElement("container_label")
		items[i].DXFReference = objectRefDXFReference("container_label")
	}
	if err := s.applyApplicationViewTargets(ctx, items, "container_label", "CONTAINER_LABEL", mode); err != nil {
		return nil, err
	}
	return items, nil
}

func projectApplicationViews(rows []designmodel.ApplicationReference) []ApplicationViewRef {
	var items []ApplicationViewRef
	for _, row := range rows {
		item := ApplicationViewRef{Seq: row.Integer("SEQ_NUM"), RefOI: row.Integer("REF_OI"), OutputOI: row.Text("OUTPUT_OI"), TypeCode: row.Text("PREVIEW_TYPE")}
		// ISDEFAULT is a catalog bit, so every true spelling is true: Access
		// stores -1 and the published text may be "true" or "1".
		item.IsDefault = truthyDBValue(row.Text("ISDEFAULT"))
		items = append(items, item)
	}
	return items
}

func (s Store) applicationReferenceRows(ctx context.Context, spec rowstore.ApplicationReferenceRead) ([]designmodel.ApplicationReference, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("application references require the shared read model")
	}
	rows, _, err := s.readModel.ApplicationReferences(ctx, spec)
	return rows, err
}

// applyApplicationViewTargets names the container design and the output device
// of a whole batch of views, two queries per table rather than two per row.
//
// Container labels are versionless, so both tables resolve through the reference
// header reader the other container-label and output-device references use. A
// stored number with no CONTAINER_LABEL row keeps the number it stores and gains
// no invented name: the design names a container design this repository does not
// hold, and saying so is the answer.
// applyApplicationViewTargets fills in what each view names. The design record
// comes from the table the schema registers REF_OI at, and the preview device
// from OUTDEV, which is what OUTPUT_OI names.
func (s Store) applyApplicationViewTargets(ctx context.Context, items []ApplicationViewRef, kind, targetTable, mode string) error {
	if len(items) == 0 {
		return nil
	}
	targetOIs := make([]int64, 0, len(items))
	outputOIs := make([]int64, 0, len(items))
	for _, item := range items {
		targetOIs = append(targetOIs, item.RefOI)
		outputOIs = append(outputOIs, parseInt(item.OutputOI))
	}
	targets, err := s.resolveOIs(ctx, kind, targetTable, targetOIs)
	if err != nil {
		return err
	}
	outputs, err := s.resolveOIs(ctx, "output_device", "OUTDEV", outputOIs)
	if err != nil {
		return err
	}
	byTargetOI := make(map[int64]ObjectRef, len(targets))
	for _, target := range targets {
		byTargetOI[target.OI] = target
	}
	byDeviceOI := make(map[int64]ObjectRef, len(outputs))
	for _, output := range outputs {
		byDeviceOI[output.OI] = output
	}
	for i := range items {
		// A number that names no row there is a dangling reference: keep the
		// stored OI and say nothing about the object.
		if target, held := byTargetOI[items[i].RefOI]; held && target.OI != 0 && target.Name != "" {
			items[i].OI = target.OI
			items[i].Version = target.Version
			items[i].DisplayVersion = displayVersion(target.Version)
			items[i].Name = target.Name
			// CONTAINER_LABEL has no VERSION_STATUS, so a versionless row states no
			// status instead of the WIP that status 0 would print.
			if target.Version != 0 {
				items[i].Status = target.Status
				items[i].StatusLabel = VersionStatusLabel(target.Status)
			}
		}
		if outputRefOI := parseInt(items[i].OutputOI); outputRefOI != 0 {
			items[i].OutputName = byDeviceOI[outputRefOI].Name
		}
	}
	return nil
}

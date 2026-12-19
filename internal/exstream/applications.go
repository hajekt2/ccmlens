package exstream

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

func (s Store) ListApplications(ctx context.Context, mode string) ([]ApplicationVersion, error) {
	s = s.WithMode(mode)
	if s.readModel == nil {
		return nil, fmt.Errorf("application reads require the shared read model")
	}
	selection := designmodel.ModeLatest
	if mode == "approved" {
		selection = designmodel.ModeApproved
	}
	rows, _, err := s.readModel.ListApplications(ctx, selection)
	if err != nil {
		return nil, err
	}
	var items []ApplicationVersion
	for _, row := range rows {
		items = append(items, projectApplicationVersion(row))
	}
	return s.withFolderPaths(ctx, items), nil
}

// ApplicationVersions is the published view over the model's typed history.
// The model also supplies the shared folder inventory for path enrichment.
func (s Store) ApplicationVersions(ctx context.Context, model *designmodel.Model, name string) ([]ApplicationVersion, designmodel.LoadStats, error) {
	rows, stats, err := applicationVersionHistory(ctx, model, name)
	if err != nil {
		return nil, stats, err
	}
	if len(rows) == 0 {
		return nil, stats, notFoundf("application %q not found", name)
	}
	var items []ApplicationVersion
	for _, row := range rows {
		items = append(items, projectApplicationVersion(row.Scalars()))
	}
	items, folderStats := s.WithReadModel(model).withFolderPathsStats(ctx, items)
	mergeReadStats(&stats, folderStats)
	return items, stats, nil
}

// applicationVersionHistory reads the stored versions of the application
// identity one argument names through the one version-history read, so
// app versions and the snapshot's version resolution are the same two readings
// of one history.
//
// An APPLICATION row is a version header whose NAME is always filled, so
// a stored NULL NAME is refused here. The versioned kinds that legitimately store an unnamed header, such
// as the inline rule a component owns, are served by the shared read without that
// demand; the application route asks for it and nothing else does.
func applicationVersionHistory(ctx context.Context, model *designmodel.Model, application string) ([]designmodel.KindVersionHeader, designmodel.LoadStats, error) {
	identity, ok := designmodel.KindIdentityForKind(designmodel.KindApplication)
	if !ok {
		return nil, designmodel.LoadStats{}, fmt.Errorf("application has no registered versioned identity")
	}
	rows, stats, err := kindHistories(ctx, model, identity, application)
	if err != nil {
		return nil, stats, err
	}
	for _, row := range rows {
		if _, ok := row.Name.Text(); !ok {
			return nil, stats, fmt.Errorf("application history requires a non-NULL NAME")
		}
	}
	return rows, stats, nil
}

func (s Store) ApplicationDescription(ctx context.Context, name, mode string) (ApplicationDescription, error) {
	// Every reference this description resolves follows the mode the caller
	// asked for; see Store.WithMode.
	s = s.WithMode(mode)
	app, err := s.selectApplicationProperties(ctx, name, mode)
	if err != nil {
		return ApplicationDescription{}, err
	}
	result := ApplicationDescription{
		Application: app,
		Mode:        mode,
	}
	result.Documents, err = s.graphObjects(ctx, "APPL_X_DOCUMENT", "DOCUMENT", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	if err := s.enrichDocumentGraphObjects(ctx, result.Documents); err != nil {
		return result, err
	}
	result.VariableRefs, err = s.resolveObjectRefs(ctx, "variable", "E_VARIABLE", app.VariableOIs)
	if err != nil {
		return result, err
	}
	result.MetadataRefs, result.MetadataVariables, err = s.contentTreeMetadataVariableRefs(ctx, contentTreeResourceOwners{
		Applications: []objectVersion{{OI: app.OI, Version: app.Version}},
	})
	if err != nil {
		return result, err
	}
	result.Application.LocaleName, _ = s.localeName(ctx, app.LocaleOI)
	result.ApplicationVars, err = s.applicationVariables(ctx, app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	result.OutputQueues, err = s.graphObjects(ctx, "APPL_X_QUEUE", "OUTPUT_QUEUE", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	if err := s.enrichOutputQueueGraphObjects(ctx, result.OutputQueues); err != nil {
		return result, err
	}
	result.DataFiles, err = s.graphObjects(ctx, "APPL_X_DATAFILE", "EX_DATAFILE", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	if err := s.enrichDataFileGraphObjects(ctx, result.DataFiles); err != nil {
		return result, err
	}
	result.StyleSheets, err = s.graphObjects(ctx, "APPL_X_STYLESHEET", "STYLE_SHEET", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	result.PaperTypes, err = s.graphObjects(ctx, "APPL_X_PAPERTYPE", "E_PAPERTYPE", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	result.Campaigns, err = s.graphObjects(ctx, "APPL_X_CAMPAIGN", "CAMPAIGN", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	result.InteractiveViews, err = s.applicationViewRefs(ctx, "APPL_X_EMPDESIGN", app.ApplicationVersion, mode, false)
	if err != nil {
		return result, err
	}
	result.AuthorViews, err = s.applicationViewRefs(ctx, "APPL_X_COMDESPREV", app.ApplicationVersion, mode, true)
	if err != nil {
		return result, err
	}
	result.IncludedApps, err = s.graphObjects(ctx, "APPL_X_APPL", "APPLICATION", app.ApplicationVersion, mode)
	if err != nil {
		return result, err
	}
	result.IncludedByApps, err = s.applicationIncludedBy(ctx, app.OI, mode)
	if err != nil {
		return result, err
	}
	result.SearchKeys, err = s.applicationSearchKeys(ctx, app.ApplicationVersion)
	if err != nil {
		return result, err
	}
	result.BarcodePrefixes, err = s.applicationBarcodePrefixes(ctx, app.ApplicationVersion)
	if err != nil {
		return result, err
	}
	result.LifecycleFindings = append(applicationDescriptionFindings(result),
		approvalGapFindings(objectRefLists(&result))...)
	result.Warnings = applicationEnumWarnings(app)
	return result, nil
}

func (s Store) ApplicationGraph(ctx context.Context, name, mode string) (ApplicationGraph, error) {
	s = s.WithMode(mode)
	app, err := s.selectApplicationProperties(ctx, name, mode)
	if err != nil {
		return ApplicationGraph{}, err
	}
	app.LocaleName, _ = s.localeName(ctx, app.LocaleOI)

	graph := ApplicationGraph{
		Application: app,
		Mode:        mode,
	}

	graph.Documents, err = s.graphObjects(ctx, "APPL_X_DOCUMENT", "DOCUMENT", app.ApplicationVersion, mode)
	if err != nil {
		return graph, err
	}
	if err := s.enrichDocumentGraphObjects(ctx, graph.Documents); err != nil {
		return graph, err
	}

	graph.OutputQueues, err = s.graphObjects(ctx, "APPL_X_QUEUE", "OUTPUT_QUEUE", app.ApplicationVersion, mode)
	if err != nil {
		return graph, err
	}
	if err := s.enrichOutputQueueGraphObjects(ctx, graph.OutputQueues); err != nil {
		return graph, err
	}

	graph.DataFiles, err = s.graphObjects(ctx, "APPL_X_DATAFILE", "EX_DATAFILE", app.ApplicationVersion, mode)
	if err != nil {
		return graph, err
	}
	if err := s.enrichDataFileGraphObjects(ctx, graph.DataFiles); err != nil {
		return graph, err
	}

	graph.Variables, err = s.graphObjects(ctx, "APPL_X_VARIABLE", "E_VARIABLE", app.ApplicationVersion, mode)
	if err != nil {
		return graph, err
	}
	graph.VariableRefs, err = s.resolveObjectRefs(ctx, "variable", "E_VARIABLE", app.VariableOIs)
	if err != nil {
		return graph, err
	}
	graph.MetadataRefs, graph.MetadataVariables, err = s.contentTreeMetadataVariableRefs(ctx, contentTreeResourceOwners{
		Applications: []objectVersion{{OI: app.OI, Version: app.Version}},
	})
	if err != nil {
		return graph, err
	}

	graph.StyleSheets, err = s.graphObjects(ctx, "APPL_X_STYLESHEET", "STYLE_SHEET", app.ApplicationVersion, mode)
	if err != nil {
		return graph, err
	}

	graph.PaperTypes, err = s.graphObjects(ctx, "APPL_X_PAPERTYPE", "E_PAPERTYPE", app.ApplicationVersion, mode)
	if err != nil {
		return graph, err
	}

	graph.Campaigns, err = s.graphObjects(ctx, "APPL_X_CAMPAIGN", "CAMPAIGN", app.ApplicationVersion, mode)
	if err != nil {
		return graph, err
	}

	graph.InteractiveViews, err = s.applicationViewRefs(ctx, "APPL_X_EMPDESIGN", app.ApplicationVersion, mode, false)
	if err != nil {
		return graph, err
	}

	graph.AuthorViews, err = s.applicationViewRefs(ctx, "APPL_X_COMDESPREV", app.ApplicationVersion, mode, true)
	if err != nil {
		return graph, err
	}

	graph.IncludedApps, err = s.graphObjects(ctx, "APPL_X_APPL", "APPLICATION", app.ApplicationVersion, mode)
	if err != nil {
		return graph, err
	}
	graph.IncludedByApps, err = s.applicationIncludedBy(ctx, app.OI, mode)
	if err != nil {
		return graph, err
	}
	graph.SearchKeys, err = s.applicationSearchKeys(ctx, app.ApplicationVersion)
	if err != nil {
		return graph, err
	}
	graph.BarcodePrefixes, err = s.applicationBarcodePrefixes(ctx, app.ApplicationVersion)
	if err != nil {
		return graph, err
	}

	graph.UnresolvedRefs = append(graph.UnresolvedRefs, unresolved("document", graph.Documents)...)
	graph.UnresolvedRefs = append(graph.UnresolvedRefs, unresolved("output_queue", graph.OutputQueues)...)
	graph.UnresolvedRefs = append(graph.UnresolvedRefs, unresolved("data_file", graph.DataFiles)...)
	graph.UnresolvedRefs = append(graph.UnresolvedRefs, unresolved("variable", graph.Variables)...)
	graph.UnresolvedRefs = append(graph.UnresolvedRefs, unresolvedObjectRefs("variable_ref", graph.VariableRefs)...)
	graph.UnresolvedRefs = append(graph.UnresolvedRefs, unresolvedObjectRefs("metadata", graph.MetadataRefs)...)
	graph.UnresolvedRefs = append(graph.UnresolvedRefs, unresolvedObjectRefs("metadata_variable", graph.MetadataVariables)...)
	graph.UnresolvedRefs = append(graph.UnresolvedRefs, unresolved("style_sheet", graph.StyleSheets)...)
	graph.UnresolvedRefs = append(graph.UnresolvedRefs, unresolved("paper_type", graph.PaperTypes)...)
	graph.UnresolvedRefs = append(graph.UnresolvedRefs, unresolved("campaign", graph.Campaigns)...)
	graph.UnresolvedRefs = append(graph.UnresolvedRefs, unresolved("application", graph.IncludedApps)...)
	graph.LifecycleFindings = append(lifecycleFindings(graph), approvalGapFindings(objectRefLists(&graph))...)
	graph.Summary = applicationGraphSummary(graph)

	return graph, nil
}

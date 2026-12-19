package cli

import (
	"reflect"

	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/hajekt2/ccmlens/internal/version"
)

var payloads = func() []Payload {
	register := func(kind output.Kind, sample any, description string) Payload {
		return Payload{Kind: kind, Type: reflect.TypeOf(sample), Description: description}
	}
	registered := []Payload{
		register(KindAppContentTree, exstream.ApplicationContentTree{},
			"An application's decoded content hierarchy, bounded by --max-depth."),
		register(KindAppDescribe, exstream.ApplicationDescription{},
			"One application with its typed detail and reverse-usage collections."),
		register(KindAppGraph, exstream.ApplicationGraph{},
			"An application's documents, queues, data files, and variables."),
		register(KindAppList, []exstream.ApplicationVersion{},
			"Every application in the repository, at the selected version mode."),
		register(KindAppReport, exstream.ApplicationSnapshot{},
			"A whole application snapshot, the input a diff compares."),
		register(KindAppVersions, []exstream.ApplicationVersion{},
			"The stored versions of one application."),
		register(KindConnect, connectResult{},
			"The connectivity probe and the repository's own schema version."),
		register(KindCapabilities, Capabilities{},
			"The build, JSON contracts, design.* operations, and validated repository format coverage."),
		register(KindContentEncodingCheck, exstream.ContentEncodingCheckResult{},
			"Decoded text checked against a target character encoding."),
		register(KindContentExtract, exstream.ContentExtractResult{},
			"All decoded correspondence text for one application."),
		register(KindContentSearch, exstream.ContentSearchResult{},
			"Decoded repository text matching a search pattern."),
		register(KindContractList, []ContractSummary{},
			"The payload kinds this build writes, and where each one's schema is."),
		register(KindDBApplications, []exstream.ApplicationVersion{},
			"Every application in the repository, at the selected version mode."),
		register(KindDBAssets, exstream.AssetInventory{},
			"Standalone original-image and library-component thumbnail resources."),
		register(KindDBAssetsExtract, exstream.AssetExtraction{},
			"One exact standalone image resource written to a new output file."),
		register(KindDBCompatibility, exstream.RepositoryCompatibility{},
			"The repository schema version verdict for this build."),
		register(KindDBContentPayloads, exstream.ContentPayloadInventory{},
			"Which tables carry CONTENT payloads and how many decode."),
		register(KindDBCoverage, exstream.RepositoryCoverage{},
			"Row and column population for every known object and relation table."),
		register(KindDBDecodeHealth, exstream.ContentDecodeHealth{},
			"Where CONTENT decoding stops, by payload family."),
		register(KindDBEvents, exstream.EventLog{},
			"The repository's own change event log."),
		register(KindDBInspect, exstream.RepositoryInspection{},
			"Driver, repository version, core tables, and system row counts."),
		register(KindDBRows, CatalogRowsExport{}, "One bounded typed non-CONTENT catalog row page; restricted cells are redacted unless exported to a new private file."),
		register(KindDocumentDescribe, exstream.DocumentDescription{},
			"One document with its typed detail and reverse-usage collections."),
		register(KindError, ErrorDetail{},
			"A failed command, written to standard error. Standard output stays reserved for success."),
		register(KindObjectDescribe, exstream.ObjectDescription{},
			"One standalone object of any describe-only family."),
		register(KindObjectVersions, []exstream.ObjectVersion{},
			"Every stored version of the objects of a versioned kind that carry one name, oldest stored VERSION first within each object."),
		register(KindObjectWhereUsed, exstream.WhereUsed{},
			"One object's direct users and the sections, documents, and applications they reach."),
		register(KindOutputConfiguration, exstream.OutputConfiguration{},
			"Output queue/device configuration facts and stored-condition checks for one selected queue, device and report file; complete reports whether this input's values and references resolved, never an Engine readiness certificate."),
		register(KindObjectKinds, []objectKindSummary{},
			"The standalone object kinds this CLI can discover."),
		register(KindObjectList, objectListResult{},
			"Lightweight identities for one standalone object kind."),
		register(KindObjectSearch, objectSearchResult{},
			"Lightweight identities matching a name fragment."),
		register(KindSchemaDescribe, []database.ColumnInfo{},
			"The columns of one database table."),
		register(KindSchemaTables, []database.TableInfo{},
			"The tables and views in the active profile."),
		register(KindVariableSearch, exstream.VariableSearchResult{},
			"Variables matching a name fragment, with their roles."),
		register(KindVersion, version.Info{},
			"The build that produced the output, mirroring the envelope's generator."),
	}
	return registered
}()

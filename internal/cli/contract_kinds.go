package cli

import "github.com/hajekt2/ccmlens/internal/output"

// The payload kinds this CLI writes under the envelope's "data" member.
//
// A kind names a shape, not a command. Several commands share one shape on
// purpose: every describe-only object family returns the same
// exstream.ObjectDescription, so 39 commands publish one schema rather than 39
// copies of it. A consumer branches on the kind, not on the command it happened
// to run.
const (
	KindAppContentTree       output.Kind = "app.content-tree"
	KindAppDescribe          output.Kind = "app.describe"
	KindAppGraph             output.Kind = "app.graph"
	KindAppList              output.Kind = "app.list"
	KindAppReport            output.Kind = "app.report"
	KindAppVersions          output.Kind = "app.versions"
	KindConnect              output.Kind = "connect"
	KindCapabilities         output.Kind = "capabilities"
	KindContentEncodingCheck output.Kind = "content.encoding-check"
	KindContentExtract       output.Kind = "content.extract"
	KindContentSearch        output.Kind = "content.search"
	KindContractList         output.Kind = "contract.list"
	KindDBApplications       output.Kind = "db.applications"
	KindDBAssets             output.Kind = "db.assets"
	KindDBAssetsExtract      output.Kind = "db.assets.extract"
	KindDBCompatibility      output.Kind = "db.compatibility"
	KindDBContentPayloads    output.Kind = "db.content-payloads"
	KindDBCoverage           output.Kind = "db.coverage"
	KindDBDecodeHealth       output.Kind = "db.decode-health"
	KindDBEvents             output.Kind = "db.events"
	KindDBInspect            output.Kind = "db.inspect"
	KindDBRows               output.Kind = "db.rows"
	KindDocumentDescribe     output.Kind = "document.describe"
	KindError                output.Kind = "error"
	KindObjectDescribe       output.Kind = "object.describe"
	KindObjectVersions       output.Kind = "object.versions"
	KindObjectWhereUsed      output.Kind = "object.where-used"
	KindOutputConfiguration  output.Kind = "output.configuration"
	KindObjectKinds          output.Kind = "object.kinds"
	KindObjectList           output.Kind = "object.list"
	KindObjectSearch         output.Kind = "object.search"
	KindSchemaDescribe       output.Kind = "schema.describe"
	KindSchemaTables         output.Kind = "schema.tables"
	KindVariableSearch       output.Kind = "variable.search"
	KindVersion              output.Kind = "version"
)

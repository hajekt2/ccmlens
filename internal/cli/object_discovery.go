package cli

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"github.com/spf13/cobra"
)

const (
	maxObjectSearchOffset = 10000
	maxObjectSearchLimit  = 1000
)

type objectDiscoveryFamily struct {
	exstream.ObjectDiscoverySpec
	classification exstream.ObjectKindClassification
	evidence       exstream.DescriptionEvidence
	describe       string
}

// objectListResult is a page of one object kind. Offset, Limit, and HasMore
// travel with the objects because a connector that only sees the array cannot
// tell a complete kind from a truncated one, and a listing that looks complete
// when it is not turns missing data into an apparently exhaustive inventory.
// They carry the same meaning as their objectSearchResult counterparts, so one
// pager reads both.
type objectListResult struct {
	Kind    string `json:"kind"`
	Mode    string `json:"mode"`
	Offset  int    `json:"offset"`
	Limit   int    `json:"limit"`
	HasMore bool   `json:"has_more"`
	// References is present exactly when the listing filters on references, and
	// names the stored families that had to hold no row. A connector that sees
	// only the array cannot tell which families answered "unused", and an
	// incomplete closure would read as an exhaustive cleanup list.
	References []exstream.UnusedReference `json:"references,omitempty"`
	Objects    []exstream.ObjectSummary   `json:"objects"`
}

// AnswerBound reports that this page stopped at --limit with more objects of the
// kind behind it, so a table or CSV of a kind holding thousands of objects does
// not read as an inventory of that kind.
func (r objectListResult) AnswerBound() (int, string, bool) {
	if !r.HasMore {
		return 0, "", false
	}
	return len(r.Objects), "objects", true
}

type objectKindSummary struct {
	Kind            string `json:"kind"`
	Table           string `json:"table"`
	Classification  string `json:"classification"`
	Evidence        string `json:"evidence"`
	DescribeCommand string `json:"describe_command"`
}

type objectSearchResult struct {
	Term    string                   `json:"term"`
	Kind    string                   `json:"kind,omitempty"`
	Mode    string                   `json:"mode"`
	Offset  int                      `json:"offset"`
	Limit   int                      `json:"limit"`
	HasMore bool                     `json:"has_more"`
	Objects []exstream.ObjectSummary `json:"objects"`
}

// AnswerBound reports that this search stopped at --limit with more matches
// behind the page, which is the fact a reader of a table or CSV cannot otherwise
// tell from a full page.
func (r objectSearchResult) AnswerBound() (int, string, bool) {
	if !r.HasMore {
		return 0, "", false
	}
	return len(r.Objects), "objects", true
}

// libraryRulePopulation keeps the rule family to the standalone library rules a
// user manages. LIBRARYRULE stores both those rows and the unnamed inline rule
// an owner carries, and INLIBRARY tells them apart. It is a discovery predicate
// rather than an identity subtype: describe and where-used must keep answering
// for an inline rule by the OI its owner names.
var libraryRulePopulation = rowstore.Term{Column: "INLIBRARY", Values: []rowstore.Value{rowstore.BoolValue(rowstore.BoolTrue)}}

func objectDiscoveryFamilies() []objectDiscoveryFamily {
	standalone := map[string]exstream.ObjectKindManifestEntry{}
	for _, entry := range exstream.ObjectKindManifest() {
		if entry.Classification == exstream.ObjectKindStandaloneObject {
			standalone[entry.Kind] = entry
		}
	}
	makeFamily := func(kind, manifestKind, name string, version, status bool, stored ...rowstore.Term) objectDiscoveryFamily {
		entry := standalone[manifestKind]
		var predicate, exclude rowstore.Predicate
		where := ""
		if identity, ok := designmodel.KindIdentityForKind(kind); ok && identity.Subtype != nil {
			selector := identity.Subtype
			where = exstream.KindIdentityWhere(identity)
			selected := rowstore.Predicate{{Column: selector.Column, Values: []rowstore.Value{rowstore.Int32Value(selector.Value)}}}
			switch selector.Operator {
			case "=":
				predicate = selected
			case "<>":
				exclude = selected
			}
		}
		return objectDiscoveryFamily{ObjectDiscoverySpec: exstream.ObjectDiscoverySpec{Kind: kind, Table: entry.Table, NameColumn: name, HasVersion: version, HasStatus: status, Predicate: append(predicate, stored...), Exclude: exclude, Where: where}, classification: entry.Classification, evidence: entry.Evidence, describe: entry.DescribeCommandFor(kind)}
	}
	return []objectDiscoveryFamily{
		makeFamily(designmodel.KindApplication, designmodel.KindApplication, "NAME", true, true), makeFamily(designmodel.KindDocument, designmodel.KindDocument, "NAME", true, true),
		makeFamily(designmodel.KindPage, "page_or_paragraph", "NAME", true, true), makeFamily(designmodel.KindParagraph, "page_or_paragraph", "NAME", true, true),
		makeFamily(designmodel.KindSection, designmodel.KindSection, "NAME", true, true), makeFamily(designmodel.KindVariable, designmodel.KindVariable, "NAME", true, true), makeFamily(designmodel.KindRule, designmodel.KindRule, "NAME", true, true, libraryRulePopulation), makeFamily(designmodel.KindLibraryComponent, designmodel.KindLibraryComponent, "NAME", true, true),
		makeFamily(designmodel.KindFunction, designmodel.KindFunction, "NAME", true, true), makeFamily(designmodel.KindFormField, designmodel.KindFormField, "NAME", true, true), makeFamily("hyperlink_anchor", "hyperlink_anchor", "NAME", false, false), makeFamily(designmodel.KindEditableProperty, designmodel.KindEditableProperty, "NAME", true, true),
		makeFamily(designmodel.KindDataFile, designmodel.KindDataFile, "NAME", true, true), makeFamily(designmodel.KindOutputQueue, designmodel.KindOutputQueue, "NAME", true, true), makeFamily(designmodel.KindOutputDevice, designmodel.KindOutputDevice, "NAME", true, true), makeFamily(designmodel.KindBinContent, designmodel.KindBinContent, "NAME", true, true),
		makeFamily("folder", "folder", "NAME", false, false), makeFamily(designmodel.KindPaperType, designmodel.KindPaperType, "NAME", true, true), makeFamily(designmodel.KindPageTemplate, designmodel.KindPageTemplate, "NAME", true, true), makeFamily(designmodel.KindMessageTemplate, designmodel.KindMessageTemplate, "NAME", true, true),
		makeFamily("message_type", "message_type", "NAME", false, false), makeFamily("metadata", "metadata", "NAME", false, false), makeFamily("named_flow", "named_flow", "NAME", false, true), makeFamily(designmodel.KindStylesheet, designmodel.KindStylesheet, "NAME", true, true),
		makeFamily("style", "style", "NAME", false, false), makeFamily(designmodel.KindCascadingStylesheet, designmodel.KindCascadingStylesheet, "NAME", true, true), makeFamily(designmodel.KindLanguage, designmodel.KindLanguage, "NAME", true, true), makeFamily(designmodel.KindBannerPage, designmodel.KindBannerPage, "NAME", true, true),
		makeFamily(designmodel.KindInserter, designmodel.KindInserter, "NAME", true, true), makeFamily(designmodel.KindBarcode, designmodel.KindBarcode, "NAME", true, true), makeFamily(designmodel.KindSearchKey, designmodel.KindSearchKey, "NAME", true, true), makeFamily(designmodel.KindDesignLayer, designmodel.KindDesignLayer, "NAME", true, true),
		makeFamily(designmodel.KindNamedColor, designmodel.KindNamedColor, "NAME", true, true), makeFamily("color_family", "color_family", "NAME", false, false), makeFamily("font", "font", "FACENAME", false, false), makeFamily("font_face", "font_face", "NAME", false, false),
		makeFamily(designmodel.KindCampaign, designmodel.KindCampaign, "NAME", true, true), makeFamily("container_label", "container_label", "NAME", false, false),
		// The four repository-settings families the manifest classifies as
		// standalone objects. Each stores the versioned scoped header, so each is
		// listed with its lifecycle the way every other versioned family is; a
		// listing takes one bounded projection read per kind, not one per object.
		makeFamily(designmodel.KindEmpowerSettings, designmodel.KindEmpowerSettings, "NAME", true, true), makeFamily(designmodel.KindLiveTheme, designmodel.KindLiveTheme, "NAME", true, true),
		makeFamily(designmodel.KindRegionalSettings, designmodel.KindRegionalSettings, "NAME", true, true), makeFamily(designmodel.KindUserEncoding, designmodel.KindUserEncoding, "NAME", true, true),
	}
}

func newObjectKindsCommand() *cobra.Command {
	return &cobra.Command{Use: "kinds", Short: "List discoverable standalone object kinds", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		app, err := getApp(cmd)
		if err != nil {
			return err
		}
		items := objectDiscoveryFamilies()
		sort.Slice(items, func(i, j int) bool { return items[i].Kind < items[j].Kind })
		result := make([]objectKindSummary, 0, len(items))
		for _, item := range items {
			result = append(result, objectKindSummary{Kind: item.Kind, Table: item.Table, Classification: string(item.classification), Evidence: string(item.evidence), DescribeCommand: item.describe})
		}
		return writePayload(cmd.OutOrStdout(), app.Config.Output, KindObjectKinds, result, objectKindsTable(items), app.Version)
	}}
}

func newObjectListCommand() *cobra.Command {
	var kind, mode string
	var offset, limit int
	var unused bool
	cmd := &cobra.Command{Use: "list", Short: "List a standalone object kind", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		fetchLimit, err := pagedFetchLimit(offset, limit)
		if err != nil {
			return err
		}
		family, err := findObjectDiscoveryFamily(kind)
		if err != nil {
			return err
		}
		if err := validatedMode(mode); err != nil {
			return err
		}
		if unused && !exstream.UnusedKindSupported(family.Kind) {
			return usageErrorf("object kind %q has no established reference families for --unused; accepted kinds are %s", family.Kind, strings.Join(exstream.UnusedKinds(), ", "))
		}
		return runReadModelCommand(cmd, func(ctx context.Context, model *designmodel.Model) (objectListResult, output.Table, error) {
			// One row beyond the page is fetched so has_more is observed rather
			// than inferred from a full page, and the page is sliced here rather
			// than by a SQL OFFSET, because Access has none and every dialect
			// must page identically.
			items, families, err := unusedObjects(ctx, model, family.ObjectDiscoverySpec, mode, fetchLimit, unused)
			if err != nil {
				return objectListResult{}, output.Table{}, err
			}
			items, hasMore := selectPage(items, offset, limit)
			result := objectListResult{Kind: family.Kind, Mode: mode, Offset: offset, Limit: limit, HasMore: hasMore, References: families, Objects: items}
			return result, objectSummaryTable(items), nil
		}, func(app *App, result objectListResult, table output.Table) error {
			return writeBoundedAnswer(cmd, app.Config.Output, KindObjectList, result, table, app.Version)
		})
	}}
	cmd.Flags().StringVar(&kind, "kind", "", "standalone object kind (required)")
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	cmd.Flags().IntVar(&offset, "offset", 0, "zero-based number of objects to skip")
	cmd.Flags().IntVar(&limit, "limit", 25, "maximum number of objects to return")
	cmd.Flags().BoolVar(&unused, "unused", false, "list only objects that no stored row places or references and that are not in the Trashcan ("+strings.Join(exstream.UnusedKinds(), ", ")+")")
	_ = cmd.MarkFlagRequired("kind")
	return cmd
}

// unusedObjects runs the plain listing or its reference filter, so the two
// answers share one page bound and one ordering.
func unusedObjects(ctx context.Context, model *designmodel.Model, spec exstream.ObjectDiscoverySpec, mode string, limit int, unused bool) ([]exstream.ObjectSummary, []exstream.UnusedReference, error) {
	if unused {
		items, families, _, err := exstream.DiscoverUnusedObjects(ctx, model, spec, mode, limit)
		return items, families, err
	}
	items, _, err := exstream.DiscoverObjects(ctx, model, spec, "", mode, limit)
	return items, nil, err
}

func newObjectSearchCommand() *cobra.Command {
	var kind, mode string
	var offset, limit int
	cmd := &cobra.Command{Use: "search <term>", Short: "Search standalone objects by name", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		fetchLimit, err := pagedFetchLimit(offset, limit)
		if err != nil {
			return err
		}
		if err := validatedMode(mode); err != nil {
			return err
		}
		families := objectDiscoveryFamilies()
		if kind != "" {
			family, err := findObjectDiscoveryFamily(kind)
			if err != nil {
				return err
			}
			families = []objectDiscoveryFamily{family}
		}
		return runReadModelCommand(cmd, func(ctx context.Context, model *designmodel.Model) (objectSearchResult, output.Table, error) {
			items := make([]exstream.ObjectSummary, 0, limit+1)
			for _, family := range families {
				found, _, err := exstream.DiscoverObjects(ctx, model, family.ObjectDiscoverySpec, args[0], mode, fetchLimit)
				if err != nil {
					// A repository that holds no such table holds no objects of that kind,
					// so a search across the whole repository answers without it. A search
					// that names the kind still refuses, because that is the kind the caller
					// asked about and the missing table is the reason it cannot answer.
					if kind == "" && errors.Is(err, designmodel.ErrDiscoveryTableUnavailable) {
						continue
					}
					return objectSearchResult{}, output.Table{}, err
				}
				items = append(items, found...)
			}
			sort.Slice(items, func(i, j int) bool {
				return items[i].DiscoveryOrderLess(items[j])
			})
			items, hasMore := selectPage(items, offset, limit)
			result := objectSearchResult{Term: args[0], Kind: kind, Mode: mode, Offset: offset, Limit: limit, HasMore: hasMore, Objects: items}
			return result, objectSummaryTable(items), nil
		}, func(app *App, result objectSearchResult, table output.Table) error {
			return writeBoundedAnswer(cmd, app.Config.Output, KindObjectSearch, result, table, app.Version)
		})
	}}
	cmd.Flags().StringVar(&kind, "kind", "", "limit search to one standalone object kind")
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	cmd.Flags().IntVar(&offset, "offset", 0, "zero-based number of matching objects to skip")
	cmd.Flags().IntVar(&limit, "limit", 25, "maximum number of objects to return")
	return cmd
}

func pagedFetchLimit(offset, limit int) (int, error) {
	if offset < 0 {
		return 0, usageErrorf("offset must not be negative")
	}
	if offset > maxObjectSearchOffset {
		return 0, usageErrorf("offset must not exceed %d", maxObjectSearchOffset)
	}
	if err := validateObjectLimit(limit); err != nil {
		return 0, err
	}
	return offset + limit + 1, nil
}

func validateObjectLimit(limit int) error {
	if limit <= 0 {
		return usageErrorf("limit must be greater than zero")
	}
	if limit > maxObjectSearchLimit {
		return usageErrorf("limit must not exceed %d", maxObjectSearchLimit)
	}
	return nil
}

func selectPage(items []exstream.ObjectSummary, offset, limit int) ([]exstream.ObjectSummary, bool) {
	if offset >= len(items) {
		return []exstream.ObjectSummary{}, false
	}
	end := offset + limit
	hasMore := end < len(items)
	if end > len(items) {
		end = len(items)
	}
	return items[offset:end], hasMore
}

func newObjectDescribeCommand() *cobra.Command {
	return newObjectDescribeCommandWith(database.Open)
}

func newObjectDescribeCommandWith(open func(config.DatabaseProfile) (*database.Client, error)) *cobra.Command {
	var kind, mode string
	var includeRaw bool
	var oi int64
	cmd := &cobra.Command{Use: "describe [name-or-oi]", Short: "Describe a standalone object through its typed command", Args: descriptionIdentifierArgs, RunE: func(cmd *cobra.Command, args []string) error {
		family, err := findObjectDiscoveryFamily(kind)
		if err != nil {
			return err
		}
		if err := validatedMode(mode); err != nil {
			return err
		}
		if cmd.Flags().Changed("oi") {
			if family.Kind != "language" {
				return usageErrorf("--oi is supported only for --kind language")
			}
			return runLanguageDescription(cmd, open, args, oi, mode, includeRaw)
		}
		if family.Kind == "folder" {
			return runFolderDescription(cmd, open, args[0], mode)
		}
		if family.Kind == "named_flow" {
			return runNamedFlowDescription(cmd, open, args[0], mode, includeRaw)
		}
		if family.Kind == "message_type" {
			return runMessageTypeDescription(cmd, open, args[0], mode, includeRaw)
		}
		if family.Kind == "container_label" {
			return runContainerLabelDescription(cmd, open, args[0], mode, includeRaw)
		}
		if family.Kind == "color_family" {
			return runColorFamilyDescription(cmd, open, args[0], mode, includeRaw)
		}
		if family.Kind == "font" {
			return runFontDescription(cmd, open, args[0], mode, includeRaw)
		}
		if family.Kind == "variable" {
			return runVariableDescription(cmd, open, args[0], mode, includeRaw)
		}
		if family.Kind == "page" {
			return runPageDescription(cmd, open, args[0], mode, includeRaw)
		}
		return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) (any, output.Table, error) {
			result, err := describeDiscoveredObject(ctx, store, family.ObjectDiscoverySpec, args[0], mode)
			if err != nil {
				return nil, output.Table{}, err
			}
			if description, ok := result.(exstream.ObjectDescription); ok {
				if !includeRaw {
					description.Columns = nil
				}
				return description, objectDescriptionTable(description), nil
			}
			switch description := result.(type) {
			case exstream.ApplicationDescription:
				return description, appDescriptionTable(description), nil
			case exstream.DocumentDescription:
				return description, documentDescriptionTable(description), nil
			default:
				return nil, output.Table{}, fmt.Errorf("object kind %q returned an unsupported description payload", family.Kind)
			}
		}, func(app *App, result any, table output.Table) error {
			switch description := result.(type) {
			case exstream.ObjectDescription:
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindObjectDescribe, description, table, app.Version)
			case exstream.ApplicationDescription:
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindAppDescribe, description, table, app.Version)
			case exstream.DocumentDescription:
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindDocumentDescribe, description, table, app.Version)
			default:
				return fmt.Errorf("object kind %q returned an unsupported description payload", family.Kind)
			}
		})
	}}
	cmd.Flags().StringVar(&kind, "kind", "", "standalone object kind (required)")
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	cmd.Flags().BoolVar(&includeRaw, "include-raw", false, "include raw database columns in JSON output")
	cmd.Flags().Int64Var(&oi, "oi", 0, "select an exact stored language OI, including zero; omit the positional identifier")
	_ = cmd.MarkFlagRequired("kind")
	return cmd
}

func newObjectWhereUsedCommand() *cobra.Command {
	var kind, mode, dataFile string
	cmd := &cobra.Command{Use: "where-used <name-or-oi>", Short: "Report who uses a standalone object and which documents and applications that reaches", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		whereUsedKind, err := normalizeWhereUsedKind(kind)
		if err != nil {
			return err
		}
		if err := validatedMode(mode); err != nil {
			return err
		}
		if err := validatedWhereUsedDataFile(whereUsedKind, dataFile); err != nil {
			return err
		}
		return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) (exstream.WhereUsed, output.Table, error) {
			var result exstream.WhereUsed
			var err error
			if whereUsedKind == dataFieldWhereUsedKind {
				result, err = store.DataFieldWhereUsed(ctx, dataFile, args[0], mode)
			} else {
				result, err = store.WhereUsed(ctx, whereUsedKind, args[0], mode)
			}
			if err != nil {
				return exstream.WhereUsed{}, output.Table{}, whereUsedAnswerError(err)
			}
			return result, whereUsedTable(result), nil
		}, func(app *App, result exstream.WhereUsed, table output.Table) error {
			return writeBoundedAnswer(cmd, app.Config.Output, KindObjectWhereUsed, result, table, app.Version)
		})
	}}
	cmd.Flags().StringVar(&kind, "kind", "", "object kind ("+strings.Join(exstream.WhereUsedKinds(), ", ")+")")
	cmd.Flags().StringVar(&dataFile, "data-file", "", "data file that stores the field (required with --kind data_field)")
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	_ = cmd.MarkFlagRequired("kind")
	return cmd
}

// dataFieldWhereUsedKind is the one where-used kind that is not a stored object
// of its own, so it is named with the data file that stores its layout row.
const dataFieldWhereUsedKind = "data_field"

// validatedWhereUsedDataFile keeps --data-file tied to the kind that reads it,
// so a caller who passes it with another kind is told rather than quietly
// getting the file ignored.
func validatedWhereUsedDataFile(kind, dataFile string) error {
	if kind == dataFieldWhereUsedKind {
		if strings.TrimSpace(dataFile) == "" {
			return usageErrorf("--kind %s needs --data-file: a data field is named by the file that stores it", kind)
		}
		return nil
	}
	if strings.TrimSpace(dataFile) != "" {
		return usageErrorf("--data-file is only read with --kind %s, not %s", dataFieldWhereUsedKind, kind)
	}
	return nil
}

// whereUsedAnswerError classifies the two refusals a data-field answer can
// raise. An ambiguous field is the caller's to narrow, so it is a usage
// failure; a field that names no layout row is the source's answer and keeps
// the not-found category.
func whereUsedAnswerError(err error) error {
	if err == nil || !exstream.IsAmbiguousDataField(err) {
		return err
	}
	return usageError(err)
}

// normalizeWhereUsedKind accepts the same spellings the describe commands use
// and the hyphenated aliases the typed commands publish, so a caller who knows
// `librarycomponent` does not have to learn another word.
func normalizeWhereUsedKind(kind string) (string, error) {
	normalized := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(kind)), "-", "_")
	switch normalized {
	case "librarycomponent":
		normalized = "library_component"
	case "datafile":
		normalized = "data_file"
	case "outputqueue":
		normalized = "output_queue"
	}
	if exstream.WhereUsedKindSupported(normalized) {
		return normalized, nil
	}
	// The kind may still be one this build describes: a kind whose describe
	// reports no used-by family has no user to answer with, and saying so names
	// the measured cause instead of calling a known kind unknown.
	if family, err := findObjectDiscoveryFamily(normalized); err == nil {
		return "", usageErrorf("object kind %q publishes no used-by family, so object where-used has nothing to answer; kinds with a used-by family are %s", family.Kind, strings.Join(exstream.WhereUsedKinds(), ", "))
	}
	return "", usageErrorf("unknown where-used object kind %q; accepted kinds are %s", kind, strings.Join(exstream.WhereUsedKinds(), ", "))
}

func whereUsedTable(value exstream.WhereUsed) output.Table {
	role, field := "", ""
	if value.DataField != nil {
		role = "data_file_layout_variable"
		path := value.DataField.LayoutPath
		if path == "" {
			path = value.DataField.LogicalPath
		}
		field = strings.TrimSpace(value.DataField.DataFile + " " + path)
	}
	rows := [][]string{
		{value.Kind, value.Object.Name, intString(value.Object.OI), displayVersionString(value.Object.DisplayVersion, value.Object.Version), value.Object.StatusLabel, role, field},
	}
	for _, entry := range value.Direct {
		rows = append(rows, whereUsedRow("direct:"+entry.Kind, entry, whereUsedPath(entry.Path)))
	}
	for _, entry := range value.Impact {
		rows = append(rows, whereUsedRow(entry.Kind, entry, whereUsedPath(entry.Path)))
	}
	for _, unknown := range value.Unknown {
		rows = append(rows, []string{"unknown:" + unknown.Kind, "", intString(unknown.OI), "", "", unknown.Role, unknown.Reason})
	}
	return output.Table{
		Columns: []string{"TYPE", "NAME", "OI", "VERSION", "STATUS", "ROLE", "PATH"},
		Rows:    rows,
	}
}

func whereUsedRow(kind string, entry exstream.WhereUsedUse, path string) []string {
	return []string{kind, entry.Name, intString(entry.OI), displayVersionString(entry.DisplayVersion, entry.Version), entry.StatusLabel, entry.Role, path}
}

func whereUsedPath(steps []exstream.WhereUsedStep) string {
	parts := make([]string, 0, len(steps))
	for _, step := range steps {
		name := step.Name
		if name == "" {
			name = "#" + intString(step.OI)
		}
		parts = append(parts, step.Kind+":"+name)
	}
	return strings.Join(parts, " / ")
}

func findObjectDiscoveryFamily(kind string) (objectDiscoveryFamily, error) {
	for _, family := range objectDiscoveryFamilies() {
		if family.Kind == strings.ToLower(strings.TrimSpace(kind)) {
			return family, nil
		}
	}
	// A model-read family is neither discoverable nor unknown. Saying which it
	// is keeps an unsupported request from reading as an empty answer, and it
	// runs before the manifest because a reader family is registered there as an
	// administrative boundary with no owner to describe it through.
	if family, ok := exstream.ModelReadFamilyFor(kind); ok {
		if family.Describe != "" {
			return objectDiscoveryFamily{}, usageErrorf("object kind %q is not a discoverable standalone family; use %s", family.Kind, family.Describe)
		}
		return objectDiscoveryFamily{}, usageErrorf("object kind %q has a typed %s model read but no public describe command", family.Kind, family.Table)
	}
	for _, entry := range exstream.ObjectKindManifest() {
		if entry.Kind == strings.ToLower(strings.TrimSpace(kind)) {
			return objectDiscoveryFamily{}, usageErrorf("object kind %q is %s and is described through its owner, not directly", kind, entry.Classification)
		}
	}
	return objectDiscoveryFamily{}, usageErrorf("unknown object kind %q; run object kinds", kind)
}

func describeDiscoveredObject(ctx context.Context, store exstream.Store, spec exstream.ObjectDiscoverySpec, name, mode string) (any, error) {
	kind := spec.Kind
	// A family whose typed read takes an exact (OI, VERSION) has no name-and-mode
	// read of its own. The discovery projection the caller could already list the
	// object with selects which stored version the mode makes visible, and that
	// exact identity is what the read receives, so listing and describing cannot
	// answer different versions.
	if family, ok := exstream.ModelReadFamilyFor(kind); ok && family.Identity == exstream.ModelReadIdentityExact {
		return store.ModelReadSelectedDescription(ctx, spec, name, mode)
	}
	switch kind {
	case "application":
		return store.ApplicationDescription(ctx, name, mode)
	case "document":
		return store.DocumentDescription(ctx, name, mode)
	case "paragraph":
		return store.ParagraphDescription(ctx, name, mode)
	case "section":
		return store.SectionDescription(ctx, name, mode)
	case "data_file":
		return store.DataFileDescription(ctx, name, mode)
	case "output_queue":
		return store.OutputQueueDescription(ctx, name, mode)
	case "library_component":
		return store.LibraryComponentDescription(ctx, name, mode)
	case "rule":
		return store.RuleDescription(ctx, name, mode)
	case "function":
		return store.FunctionDescription(ctx, name, mode)
	case "form_field":
		return store.FieldDescription(ctx, name, mode)
	case "hyperlink_anchor":
		return store.HyperlinkAnchorDescription(ctx, name, mode)
	case "editable_property":
		return store.EditablePropertyDescription(ctx, name, mode)
	case "stylesheet":
		return store.StyleSheetDescription(ctx, name, mode)
	case "style":
		return store.StyleDescription(ctx, name, mode)
	case "cascading_stylesheet":
		return store.CascadingStyleSheetDescription(ctx, name, mode)
	case "paper_type":
		return store.PaperTypeDescription(ctx, name, mode)
	case "page_template":
		return store.PageTemplateDescription(ctx, name, mode)
	case "message_template":
		return store.TemplateDescription(ctx, name, mode)
	case "metadata":
		return store.MetadataDescription(ctx, name, mode)
	case "language":
		return store.LanguageDescription(ctx, name, mode)
	case "banner_page":
		return store.BannerPageDescription(ctx, name, mode)
	case "output_device":
		return store.OutputDeviceDescription(ctx, name, mode)
	case "bin_content":
		return store.BinContentDescription(ctx, name, mode)
	case "inserter":
		return store.InserterDescription(ctx, name, mode)
	case "barcode":
		return store.BarcodeDescription(ctx, name, mode)
	case "search_key":
		return store.SearchKeyDescription(ctx, name, mode)
	case "design_layer":
		return store.DesignLayerDescription(ctx, name, mode)
	case "named_color":
		return store.NamedColorDescription(ctx, name, mode)
	case "font_face":
		return store.FontFaceDescription(ctx, name, mode)
	case "campaign":
		return store.CampaignDescription(ctx, name, mode)
	case "user_encoding":
		return store.UserEncodingDescription(ctx, name, mode)
	case "regional_settings":
		return store.RegionalSettingsDescription(ctx, name, mode)
	}
	return nil, fmt.Errorf("object kind %q has no describe dispatcher", kind)
}

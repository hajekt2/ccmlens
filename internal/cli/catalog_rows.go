package cli

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"time"

	"github.com/hajekt2/ccmlens/internal/catalog"
	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/hajekt2/ccmlens/internal/rowstore"
	"github.com/hajekt2/ccmlens/internal/version"
	"github.com/spf13/cobra"
)

// CatalogRowsExport is a logical stored-value export, not a backup or a
// complete stored row. Ordered cells preserve NULL, empty and unavailable as
// distinct states.
type CatalogRowsExport struct {
	CatalogVersion string                      `json:"catalog_version"`
	SchemaHash     string                      `json:"schema_hash"`
	Backend        string                      `json:"backend"`
	Table          string                      `json:"table"`
	PrimaryKey     []string                    `json:"primary_key"`
	Selector       rowstore.CatalogRowSelector `json:"selector"`
	Consistency    string                      `json:"consistency"`
	Lossless       bool                        `json:"lossless"`
	Columns        []catalogRowsColumn         `json:"columns"`
	Rows           [][]catalogRowsCell         `json:"rows"`
	Page           catalogRowsPaging           `json:"page"`
}
type catalogRowsColumn struct {
	Name         string                             `json:"name"`
	Kind         catalog.TypeKind                   `json:"kind"`
	Width        int                                `json:"width"`
	Availability designmodel.CatalogRowAvailability `json:"availability"`
}
type catalogRowsCell struct {
	Kind           catalog.TypeKind                `json:"kind"`
	State          designmodel.CatalogRowCellState `json:"state"`
	Integer        *int64                          `json:"integer,omitempty"`
	Boolean        *bool                           `json:"boolean,omitempty"`
	StorageInteger *int64                          `json:"storage_integer,omitempty"`
	RealBits       *string                         `json:"real_bits,omitempty"`
	Text           *string                         `json:"text,omitempty"`
	Base64         *string                         `json:"base64,omitempty"`
	ByteLength     *int                            `json:"byte_length,omitempty"`
	Calendar       *catalogRowsCalendar            `json:"calendar,omitempty"`
	StorageText    *string                         `json:"storage_text,omitempty"`
}
type catalogRowsCalendar struct {
	Year       int `json:"year"`
	Month      int `json:"month"`
	Day        int `json:"day"`
	Hour       int `json:"hour"`
	Minute     int `json:"minute"`
	Second     int `json:"second"`
	Nanosecond int `json:"nanosecond"`
}
type catalogRowsKeyCell struct {
	Column      string               `json:"column"`
	Kind        catalog.TypeKind     `json:"kind"`
	Integer     *string              `json:"integer,omitempty"`
	Text        *string              `json:"text,omitempty"`
	Calendar    *catalogRowsCalendar `json:"calendar,omitempty"`
	StorageText *string              `json:"storage_text,omitempty"`
}
type catalogRowsPaging struct {
	Limit        int                      `json:"limit"`
	MaxPageBytes int64                    `json:"max_page_bytes"`
	MaxCellBytes int64                    `json:"max_cell_bytes"`
	HasMore      bool                     `json:"has_more"`
	Continuation string                   `json:"continuation,omitempty"`
	NextAfterKey *catalogRowsContinuation `json:"next_after_key,omitempty"`
}
type catalogRowsContinuation struct {
	FormatVersion    int                         `json:"format_version"`
	CatalogVersion   string                      `json:"catalog_version"`
	SchemaHash       string                      `json:"schema_hash"`
	Table            string                      `json:"table"`
	Selector         rowstore.CatalogRowSelector `json:"selector"`
	Limit            int                         `json:"limit"`
	MaxPageBytes     int64                       `json:"max_page_bytes"`
	MaxCellBytes     int64                       `json:"max_cell_bytes"`
	IncludeSensitive bool                        `json:"include_sensitive"`
	Target           database.TargetDescriptor   `json:"target"`
	Schema           string                      `json:"schema"`
	Key              []catalogRowsKeyCell        `json:"key"`
	AfterKey         []catalogRowsKeyCell        `json:"after_key"`
}
type catalogRowsOptions struct {
	keyFile, historyFile, afterFile, outputFile string
	page, sensitive                             bool
	limit                                       int
	pageBytes, cellBytes                        int64
}

func newCatalogRowsCommand() *cobra.Command {
	o := catalogRowsOptions{}
	cmd := &cobra.Command{Use: "rows TABLE", Short: "Export one bounded page of typed non-CONTENT catalog rows", Args: cobra.ExactArgs(1), Annotations: map[string]string{"json_default": "true"}}
	cmd.RunE = func(cmd *cobra.Command, args []string) error { return runCatalogRows(cmd, args[0], o) }
	f := cmd.Flags()
	f.StringVar(&o.keyFile, "key-file", "", "private JSON file containing every typed primary-key cell")
	f.StringVar(&o.historyFile, "history-key-file", "", "private JSON file containing the typed OI cell")
	f.BoolVar(&o.page, "page", false, "explicitly enumerate a bounded table page")
	f.StringVar(&o.afterFile, "after-file", "", "preceding db.rows JSON envelope (continuation is revalidated)")
	f.IntVar(&o.limit, "limit", designmodel.CatalogRowsDefaultLimit, "rows per page, 1-1000")
	f.Int64Var(&o.pageBytes, "max-page-bytes", designmodel.CatalogRowsDefaultMaxPageBytes, "maximum complete serialized envelope bytes, up to 67108864")
	f.Int64Var(&o.cellBytes, "max-cell-bytes", designmodel.CatalogRowsDefaultMaxCellBytes, "maximum raw cell bytes, up to 16777216")
	f.BoolVar(&o.sensitive, "include-sensitive", false, "include restricted non-CONTENT cells in a new private output file only")
	f.StringVar(&o.outputFile, "output-file", "", "new private JSON destination; never overwritten")
	return cmd
}

func runCatalogRows(cmd *cobra.Command, name string, o catalogRowsOptions) error {
	app, err := getApp(cmd)
	if err != nil {
		return err
	}
	// JSON is this command's default. An explicitly selected lossy format refuses.
	if app.Config.Output != "json" && (cmd.Flags().Changed("output") || app.Config.Output != "table") {
		return usageErrorf("db rows requires JSON output")
	}
	table, ok := catalog.Current().Table(name)
	if !ok {
		return usageErrorf("db rows requires a registered catalog table")
	}
	request, err := o.request(table)
	if err != nil {
		return usageError(err)
	}
	policy, err := catalogRowsPolicy(catalog.Current())
	if err != nil {
		return err
	}
	request.Sensitivity = policy
	if o.sensitive && o.outputFile == "" {
		return usageErrorf("--include-sensitive requires --output-file")
	}
	// Refuse insecure destinations before fetching any sensitive values.
	if o.outputFile != "" {
		if err := catalogRowsDestination(o.outputFile); err != nil {
			return err
		}
	}
	ctx, cancel := commandContext(cmd, app)
	defer cancel()
	profile, err := config.RequireDatabaseProfile(app.Config)
	if err != nil {
		return usageErrorf("db rows requires a configured database profile")
	}
	// Reuse read_model composition, but not the general open helper: its
	// advisory logs provider errors, which are not safe for this export's
	// sensitivity policy.
	client, err := database.Open(singleConnectionAccessProfile(profile))
	if err != nil {
		return catalogRowsFailure(ctx, table, err)
	}
	defer client.Close()
	target, err := client.TargetDescriptor()
	if err != nil {
		return catalogRowsFailure(ctx, table, err)
	}
	token := catalogRowsContinuation{
		FormatVersion: 1, CatalogVersion: catalog.Current().Version(),
		SchemaHash: catalog.Current().SchemaHash(), Table: table.Name,
		Selector: request.Selector, Limit: request.Limit,
		MaxPageBytes: o.pageBytes, MaxCellBytes: o.cellBytes,
		IncludeSensitive: o.sensitive, Target: target, Schema: profile.Schema,
		Key: catalogRowsKeys(table, request.Key),
	}
	if o.afterFile != "" {
		var previous struct {
			SchemaVersion int               `json:"schema_version"`
			Kind          output.Kind       `json:"kind"`
			Generator     version.Info      `json:"generator"`
			Data          CatalogRowsExport `json:"data"`
		}
		if err := readCatalogRowsJSON(o.afterFile, designmodel.CatalogRowsMaxPageBytes, &previous); err != nil {
			return usageError(err)
		}
		next := previous.Data.Page.NextAfterKey
		if previous.SchemaVersion != output.JSONSchemaVersion || previous.Kind != KindDBRows || next == nil || !previous.Data.Page.HasMore {
			return usageErrorf("invalid catalog row continuation")
		}
		after := next.AfterKey
		next.AfterKey = nil
		if !reflect.DeepEqual(*next, token) {
			return usageErrorf("catalog row continuation does not match request or target")
		}
		request.AfterKey, err = decodeCatalogRowsKeys(table, after, false)
		if err != nil || len(request.AfterKey) != len(table.PrimaryKey) || (request.Selector == rowstore.CatalogRowSelectHistory && !request.AfterKey["OI"].Equal(request.Key["OI"])) {
			return usageErrorf("invalid catalog row continuation key")
		}
	}
	model, err := newReadModel(ctx, client)
	if err != nil {
		return catalogRowsFailure(ctx, table, err)
	}
	page, _, err := model.ReadCatalogRows(ctx, request)
	if err != nil {
		return catalogRowsFailure(ctx, table, err)
	}
	data, err := encodeCatalogRows(ctx, page, token)
	if err != nil {
		return catalogRowsFailure(ctx, table, err)
	}
	return publishCatalogRows(ctx, cmd.OutOrStdout(), o.outputFile, data, app.Version, o.pageBytes)
}

func (o catalogRowsOptions) request(table catalog.Table) (designmodel.CatalogRowRequest, error) {
	r := designmodel.CatalogRowRequest{Table: table.Name, Limit: o.limit, MaxPageBytes: o.pageBytes, MaxCellBytes: o.cellBytes, IncludeSensitive: o.sensitive}
	count := 0
	if o.page {
		count++
		r.Selector = rowstore.CatalogRowSelectPage
	}
	path := o.keyFile
	if path != "" {
		count++
		r.Selector = rowstore.CatalogRowSelectKey
	}
	if o.historyFile != "" {
		count++
		path = o.historyFile
		r.Selector = rowstore.CatalogRowSelectHistory
	}
	if count != 1 {
		return r, fmt.Errorf("choose exactly one of --key-file, --history-key-file and --page")
	}
	if o.limit < 1 || o.limit > designmodel.CatalogRowsMaxLimit || o.pageBytes < 1 || o.pageBytes > designmodel.CatalogRowsMaxPageBytes || o.cellBytes < 1 || o.cellBytes > designmodel.CatalogRowsMaxCellBytes {
		return r, fmt.Errorf("catalog row or byte bound is outside the allowed range")
	}
	if r.Selector == rowstore.CatalogRowSelectKey {
		r.Limit = 1
		if o.afterFile != "" {
			return r, fmt.Errorf("exact-key reads do not accept --after-file")
		}
	}
	if r.Selector == rowstore.CatalogRowSelectHistory && (len(table.PrimaryKey) != 2 || table.PrimaryKey[0] != "OI" || table.PrimaryKey[1] != "VERSION") {
		return r, fmt.Errorf("history requires a catalog key of (OI, VERSION)")
	}
	if path != "" {
		var input struct {
			Key []catalogRowsKeyCell `json:"key"`
		}
		if err := readCatalogRowsJSON(path, 1<<20, &input); err != nil {
			return r, err
		}
		var err error
		r.Key, err = decodeCatalogRowsKeys(table, input.Key, r.Selector == rowstore.CatalogRowSelectHistory)
		if err != nil {
			return r, err
		}
	}
	return r, nil
}

// catalogRowsPolicy resolves the reviewed column policy from the committed
// manifest, internal/catalog/column_roles.json. The manifest pins the catalog
// identity it was reviewed against, so a changed catalog refuses rather than
// defaulting a new column to ordinary.
func catalogRowsPolicy(schema *catalog.Catalog) (*designmodel.CatalogRowSensitivity, error) {
	roles, err := catalog.ColumnRolesPolicy()
	if err != nil {
		return nil, err
	}
	restricted, err := roles.RestrictedSelectors(schema)
	if err != nil {
		return nil, err
	}
	return &designmodel.CatalogRowSensitivity{Restricted: restricted}, nil
}

func decodeCatalogRowsKeys(table catalog.Table, cells []catalogRowsKeyCell, history bool) (rowstore.Row, error) {
	expected := table.PrimaryKey
	if history {
		expected = []string{"OI"}
	}
	if len(cells) != len(expected) {
		return nil, fmt.Errorf("request requires every selector key cell exactly once")
	}
	result := rowstore.Row{}
	for _, cell := range cells {
		column, ok := table.Column(cell.Column)
		allowed := false
		for _, name := range expected {
			allowed = allowed || name == cell.Column
		}
		if _, duplicate := result[cell.Column]; !ok || !allowed || duplicate || cell.Kind != column.Type.Kind {
			return nil, fmt.Errorf("invalid catalog key column or type")
		}
		if cell.Kind == catalog.TypeDateTime && cell.Calendar != nil && cell.Integer == nil && cell.Text == nil {
			d := cell.Calendar
			v := rowstore.DateTimeValue(rowstore.CalendarDateTime{Year: d.Year, Month: time.Month(d.Month), Day: d.Day, Hour: d.Hour, Minute: d.Minute, Second: d.Second, Nanosecond: d.Nanosecond})
			if cell.StorageText != nil {
				v = v.WithDateTimeText(*cell.StorageText)
			}
			if rowstore.ValidateCatalogRowValue(v) != nil {
				return nil, fmt.Errorf("invalid calendar key")
			}
			result[cell.Column] = v
			continue
		}
		if cell.Calendar != nil || cell.StorageText != nil {
			return nil, fmt.Errorf("invalid calendar key fields")
		}
		if cell.Text != nil && cell.Integer == nil && cell.Kind == catalog.TypeText {
			result[cell.Column] = rowstore.TextValue(*cell.Text)
			continue
		}
		if cell.Integer == nil || cell.Text != nil {
			return nil, fmt.Errorf("key requires exactly one kind-specific value")
		}
		n, err := strconv.ParseInt(*cell.Integer, 10, 64)
		if err != nil || strconv.FormatInt(n, 10) != *cell.Integer {
			return nil, fmt.Errorf("invalid canonical key integer")
		}
		switch cell.Kind {
		case catalog.TypeByte:
			if n < 0 || n > 255 {
				return nil, fmt.Errorf("key integer out of range")
			}
			result[cell.Column] = rowstore.ByteValue(uint8(n))
		case catalog.TypeInt16:
			if n < math.MinInt16 || n > math.MaxInt16 {
				return nil, fmt.Errorf("key integer out of range")
			}
			result[cell.Column] = rowstore.Int16Value(int16(n))
		case catalog.TypeInt32:
			if n < math.MinInt32 || n > math.MaxInt32 {
				return nil, fmt.Errorf("key integer out of range")
			}
			result[cell.Column] = rowstore.Int32Value(int32(n))
		default:
			return nil, fmt.Errorf("unsupported catalog key transport kind")
		}
	}
	return result, nil
}

func catalogRowsKeys(table catalog.Table, values rowstore.Row) []catalogRowsKeyCell {
	result := make([]catalogRowsKeyCell, 0, len(values))
	for _, name := range table.PrimaryKey {
		v, ok := values[name]
		if !ok {
			continue
		}
		c := catalogRowsKeyCell{Column: name, Kind: v.Kind()}
		if text, ok := v.Text(); ok {
			c.Text = &text
		} else if d, ok := v.DateTime(); ok {
			c.Calendar = &catalogRowsCalendar{d.Year, int(d.Month), d.Day, d.Hour, d.Minute, d.Second, d.Nanosecond}
			if s, ok := v.OriginalDateTimeStorageText(); ok {
				c.StorageText = &s
			}
		} else {
			s := strconv.FormatInt(catalogRowsInteger(v), 10)
			c.Integer = &s
		}
		result = append(result, c)
	}
	return result
}
func catalogRowsInteger(v rowstore.Value) int64 {
	var n int64
	switch v.Kind() {
	case catalog.TypeByte:
		x, _ := v.Byte()
		n = int64(x)
	case catalog.TypeInt16:
		x, _ := v.Int16()
		n = int64(x)
	case catalog.TypeInt32:
		x, _ := v.Int32()
		n = int64(x)
	}
	return n
}

func encodeCatalogRows(ctx context.Context, page designmodel.CatalogRowsPage, token catalogRowsContinuation) (CatalogRowsExport, error) {
	result := CatalogRowsExport{
		CatalogVersion: page.CatalogVersion, SchemaHash: page.SchemaHash,
		Backend: page.Backend, Table: page.Table, PrimaryKey: page.PrimaryKey,
		Selector: page.Selector, Consistency: page.Consistency, Lossless: page.Lossless,
		Columns: make([]catalogRowsColumn, 0, len(page.Columns)),
		Rows:    make([][]catalogRowsCell, 0, len(page.Rows)),
		Page: catalogRowsPaging{
			Limit: token.Limit, MaxPageBytes: token.MaxPageBytes,
			MaxCellBytes: token.MaxCellBytes, HasMore: page.HasMore,
			Continuation: page.Continuation,
		},
	}
	for _, c := range page.Columns {
		result.Columns = append(result.Columns, catalogRowsColumn{c.Name, c.Kind, c.Width, c.Availability})
	}
	for _, row := range page.Rows {
		cells := make([]catalogRowsCell, 0, len(row.Cells))
		for _, cell := range row.Cells {
			if err := ctx.Err(); err != nil {
				return CatalogRowsExport{}, err
			}
			c := catalogRowsCell{Kind: cell.Kind, State: cell.State}
			if cell.State == designmodel.CatalogRowCellValue {
				v := cell.Value
				if err := rowstore.ValidateCatalogRowValue(v); err != nil {
					return CatalogRowsExport{}, err
				}
				switch cell.Kind {
				case catalog.TypeByte, catalog.TypeInt16, catalog.TypeInt32:
					n := catalogRowsInteger(v)
					c.Integer = &n
				case catalog.TypeBool:
					x, _ := v.Bool()
					b := x == rowstore.BoolTrue
					c.Boolean = &b
					if n, ok := v.BoolStorageValue(); ok {
						c.StorageInteger = &n
					}
				case catalog.TypeReal:
					x, _ := v.Real()
					s := fmt.Sprintf("%016x", math.Float64bits(x))
					c.RealBits = &s
				case catalog.TypeText:
					s, _ := v.Text()
					c.Text = &s
				case catalog.TypeMemo:
					s, _ := v.Memo()
					c.Text = &s
				case catalog.TypeBlob:
					b, _ := v.Blob()
					s := base64.StdEncoding.EncodeToString(b)
					n := len(b)
					c.Base64 = &s
					c.ByteLength = &n
				case catalog.TypeDateTime:
					d, _ := v.DateTime()
					c.Calendar = &catalogRowsCalendar{d.Year, int(d.Month), d.Day, d.Hour, d.Minute, d.Second, d.Nanosecond}
					if s, ok := v.OriginalDateTimeStorageText(); ok {
						c.StorageText = &s
					}
				default:
					return CatalogRowsExport{}, fmt.Errorf("unknown catalog wire kind")
				}
			}
			cells = append(cells, c)
		}
		result.Rows = append(result.Rows, cells)
	}
	if page.HasMore && len(page.NextAfterKey) > 0 {
		table, _ := catalog.Current().Table(page.Table)
		token.AfterKey = catalogRowsKeys(table, page.NextAfterKey)
		result.Page.NextAfterKey = &token
	}
	return result, nil
}

func catalogRowsFailure(ctx context.Context, table catalog.Table, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	if rowstore.IsClass(err, rowstore.ErrorNotFound) {
		return codedError{code: ExitNotFound, err: fmt.Errorf("catalog row not found in %s", table.Name)}
	}
	// Only exact catalog-generated schema diagnostics are safe to reproduce.
	var stored *rowstore.StoreError
	if errors.As(err, &stored) && stored.Op == "schema" && stored.Table == table.Name && stored.Err != nil {
		err = stored.Err
	}
	for _, c := range table.Columns {
		safe := fmt.Sprintf("physical table %s is missing catalog column %s", table.Name, c.Name)
		unknown := fmt.Sprintf("%s.%s has an unknown catalog type; refusing to coerce it", table.Name, c.Name)
		if err.Error() == safe || err.Error() == unknown {
			return errors.New(err.Error())
		}
	}
	return fmt.Errorf("catalog row read refused for %s (schema, transport, compatibility or byte bound); no values published. For size refusals, reduce --limit or raise explicit byte bounds", table.Name)
}

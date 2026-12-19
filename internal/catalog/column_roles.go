package catalog

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// columnRolesJSON is the reviewed column policy. It carries policy, never schema
// facts and never rows: table and column identity, keys, types and the column
// denominator still come only from this package's catalog.
// The pin below covers the table names, column names and column types the policy
// reads, so a catalog that adds, drops, renames or re-types a column cannot
// silently inherit an ordinary classification, while a catalog that moves only
// a table number or other uncited schema fact stays reviewed.
//
//go:embed column_roles.json
var columnRolesJSON []byte

// columnRolesFormatVersion is the only policy layout this loader reads.
const columnRolesFormatVersion = 1

// contentBodyColumnName is the one catalog column name that carries a CONTENT
// payload. The exclusion is by name, not by type.
const contentBodyColumnName = "CONTENT"

// ReadRoute names one generic read route the manifest lists: the model method,
// store port and store method that serve it.
type ReadRoute struct {
	ID                  string
	ModelMethod         string
	StorePort           string
	StoreMethod         string
	CapabilityOperation string
	OutputKind          string
	CLICommand          string
}

// sensitiveSelector is one reviewed exact-table sensitivity rule. A rule either
// names exact columns or covers every non-CONTENT column of its table; it never
// names a name pattern, and it never changes the column denominator.
type sensitiveSelector struct {
	Table         string   `json:"table"`
	AllNonContent bool     `json:"all_non_content"`
	Columns       []string `json:"columns"`
}

type readRouteFile struct {
	ModelMethod         string `json:"model_method"`
	StorePort           string `json:"store_port"`
	StoreMethod         string `json:"store_method"`
	CapabilityOperation string `json:"capability_operation"`
	OutputKind          string `json:"output_kind"`
	CLICommand          string `json:"cli_command"`
}

type columnRolesFile struct {
	FormatVersion      int                      `json:"format_version"`
	ReviewedSchemaHash string                   `json:"reviewed_schema_hash"`
	ReadRoutes         map[string]readRouteFile `json:"read_routes"`
	SensitiveSelectors []sensitiveSelector      `json:"sensitive_selectors"`
}

// ColumnRoles is the parsed reviewed column policy. ReviewedSchemaHash pins the
// reviewed names-and-types identity, not catalog.SchemaHash(); see
// reviewedSchemaIdentity for what the pin covers.
type ColumnRoles struct {
	FormatVersion      int
	ReviewedSchemaHash string
	ReadRoutes         map[string]ReadRoute
	selectors          []sensitiveSelector
}

// ColumnRolesPolicy parses and validates the embedded reviewed policy. It runs
// on demand, not in package init, so a stale policy fails only the reads that
// use it.
func ColumnRolesPolicy() (*ColumnRoles, error) {
	return parseColumnRoles(columnRolesJSON)
}

func parseColumnRoles(data []byte) (*ColumnRoles, error) {
	if err := rejectDuplicatePolicyMembers(json.NewDecoder(bytes.NewReader(data)), reflect.TypeFor[columnRolesFile]()); err != nil {
		return nil, fmt.Errorf("parse reviewed column policy: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var file columnRolesFile
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("parse reviewed column policy: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("parse reviewed column policy: trailing content after the policy object (decode: %v)", err)
	}
	if file.FormatVersion != columnRolesFormatVersion {
		return nil, fmt.Errorf("reviewed column policy format_version %d, want %d", file.FormatVersion, columnRolesFormatVersion)
	}
	if file.ReviewedSchemaHash == "" {
		return nil, fmt.Errorf("reviewed column policy pins no catalog identity")
	}
	if len(file.ReadRoutes) == 0 || len(file.SensitiveSelectors) == 0 {
		return nil, fmt.Errorf("reviewed column policy names no read route or no sensitive selector")
	}
	routes := make(map[string]ReadRoute, len(file.ReadRoutes))
	for id, route := range file.ReadRoutes {
		if route.ModelMethod == "" || route.StorePort == "" || route.StoreMethod == "" || route.CapabilityOperation == "" || route.OutputKind == "" || route.CLICommand == "" {
			return nil, fmt.Errorf("read route %q is missing a model method, store port, store method, operation, kind or command", id)
		}
		routes[id] = ReadRoute{ID: id, ModelMethod: route.ModelMethod, StorePort: route.StorePort, StoreMethod: route.StoreMethod, CapabilityOperation: route.CapabilityOperation, OutputKind: route.OutputKind, CLICommand: route.CLICommand}
	}
	seenTable := make(map[string]bool, len(file.SensitiveSelectors))
	for _, selector := range file.SensitiveSelectors {
		if selector.Table == "" || selector.AllNonContent == (len(selector.Columns) > 0) {
			return nil, fmt.Errorf("sensitive selector for %q must choose all_non_content or an exact column list, not both or neither", selector.Table)
		}
		if seenTable[selector.Table] {
			return nil, fmt.Errorf("sensitive selector for table %q appears twice", selector.Table)
		}
		seenTable[selector.Table] = true
	}
	return &ColumnRoles{
		FormatVersion:      file.FormatVersion,
		ReviewedSchemaHash: file.ReviewedSchemaHash,
		ReadRoutes:         routes,
		selectors:          file.SensitiveSelectors,
	}, nil
}

// reviewedSchemaIdentity hashes the catalog facts a sensitive-column selector
// can read: the name of every table and, for every column, its name and logical
// type. Selectors resolve by exact table and column name and exclude the CONTENT
// body by name, so no selector result can change when a table number, a
// versioning class, an index, a primary key, a relation, an Access attribute or
// a source hash moves while those names and types stay put. Column order is
// irrelevant here, so the entries are sorted and only the set is hashed.
func reviewedSchemaIdentity(schema *Catalog) string {
	entries := make([]string, 0, len(schema.tables)*2)
	for _, table := range schema.tables {
		entries = append(entries, "table\t"+table.Name)
		for _, column := range table.Columns {
			entries = append(entries,
				"column\t"+table.Name+"\t"+column.Name+"\t"+string(column.Type.Kind)+
					"\t"+strconv.Itoa(column.Type.Length)+"\t"+column.Type.Reason)
		}
	}
	sort.Strings(entries)
	hash := sha256.New()
	for _, entry := range entries {
		hash.Write([]byte(entry))
		hash.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

// rejectDuplicatePolicyMembers scans one JSON value before typed decoding.
// encoding/json otherwise accepts duplicates and case aliases for struct fields,
// keeping the later value. Each object has its own duplicate set; typed objects
// also require canonical field names from their JSON tags. Map keys (route IDs)
// remain case-sensitive identities, not struct fields to normalize.
func rejectDuplicatePolicyMembers(decoder *json.Decoder, policyType reflect.Type) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delim, nested := token.(json.Delim)
	if !nested {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok {
				return fmt.Errorf("object member is not a string")
			}
			if seen[name] {
				return fmt.Errorf("duplicate JSON member %q", name)
			}
			seen[name] = true
			var memberType reflect.Type
			if policyType != nil {
				switch policyType.Kind() {
				case reflect.Struct:
					for i := 0; i < policyType.NumField(); i++ {
						field := policyType.Field(i)
						canonical := field.Tag.Get("json")
						if name == canonical {
							memberType = field.Type
							break
						}
						if strings.EqualFold(name, canonical) {
							return fmt.Errorf("noncanonical JSON member %q; use %q", name, canonical)
						}
					}
					// Unknown names still reach DisallowUnknownFields below.
				case reflect.Map:
					memberType = policyType.Elem()
				}
			}
			if err := rejectDuplicatePolicyMembers(decoder, memberType); err != nil {
				return err
			}
		}
	case '[':
		var elementType reflect.Type
		if policyType != nil && policyType.Kind() == reflect.Slice {
			elementType = policyType.Elem()
		}
		for decoder.More() {
			if err := rejectDuplicatePolicyMembers(decoder, elementType); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unexpected JSON delimiter %q", delim)
	}
	_, err = decoder.Token() // Token validates the matching closing delimiter.
	return err
}

// RestrictedSelectors expands the reviewed selectors into exact `TABLE.COLUMN`
// keys against schema. Every selector must resolve: a catalog that drops or
// renames a restricted column fails here instead of exporting that column as
// ordinary. The pin must match the reviewed names-and-types identity of schema,
// so a catalog that moves a name or a type re-reviews the policy, and one that
// moves anything else inherits it.
func (roles *ColumnRoles) RestrictedSelectors(schema *Catalog) ([]string, error) {
	if schema == nil {
		return nil, fmt.Errorf("column policy needs a catalog to expand against")
	}
	if got := reviewedSchemaIdentity(schema); got != roles.ReviewedSchemaHash {
		return nil, fmt.Errorf("column policy was reviewed for the table and column names and types pinned as %s; this catalog names and types hash to %s, so the policy does not apply to it", roles.ReviewedSchemaHash, got)
	}
	result := make([]string, 0, 96)
	seen := make(map[string]bool, 96)
	for _, selector := range roles.selectors {
		table, ok := schema.Table(selector.Table)
		if !ok {
			return nil, fmt.Errorf("sensitive selector table %s is absent from the catalog", selector.Table)
		}
		names := selector.Columns
		if selector.AllNonContent {
			names = nil
			for _, column := range table.Columns {
				if column.Name != contentBodyColumnName {
					names = append(names, column.Name)
				}
			}
		}
		for _, name := range names {
			column, ok := table.Column(name)
			if !ok {
				return nil, fmt.Errorf("sensitive selector %s.%s is absent from the catalog", selector.Table, name)
			}
			if column.Name == contentBodyColumnName {
				return nil, fmt.Errorf("sensitive selector %s.%s names a CONTENT body, which is excluded rather than restricted", selector.Table, name)
			}
			key := selector.Table + "." + name
			if seen[key] {
				return nil, fmt.Errorf("sensitive selector %s.%s is selected twice", selector.Table, name)
			}
			seen[key] = true
			result = append(result, key)
		}
	}
	sort.Strings(result)
	return result, nil
}

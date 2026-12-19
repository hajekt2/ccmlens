package exstream

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// repositoryCodeReferences reads compiled-reference children by exact owner
// version. SEQ_NUM is the variable child-array order; function children are
// sorted by OFFSET by fixupCodeNames. OWNER_TN=35 is required for formula
// variables in the shared compiled-variable table.
func (s Store) repositoryCodeReferences(ctx context.Context, table string, owners []RepositoryObjectVersion, ownerTN bool) (map[RepositoryObjectVersion][]codeNameReference, string, error) {
	result := map[RepositoryObjectVersion][]codeNameReference{}
	exists, err := s.tableExists(ctx, table)
	if err != nil {
		return result, "", err
	}
	if !exists {
		return result, "name fixup: reference table " + table + " was not read", nil
	}
	columns, err := s.tableColumnSet(ctx, table)
	if err != nil {
		return result, "", err
	}
	for _, col := range []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "REF_OI", "OFFSET", "LENGTH"} {
		if !columns[col] {
			return result, "name fixup: missing " + table + "." + col, nil
		}
	}
	if ownerTN && !columns["OWNER_TN"] {
		return result, "name fixup: missing " + table + ".OWNER_TN", nil
	}
	for start := 0; start < len(owners); start += s.batchSize() {
		batch := owners[start:min(start+s.batchSize(), len(owners))]
		if strings.HasPrefix(table, "EFUNC_X_") || strings.HasSuffix(table, "_X_FUNC") {
			projection := rowstore.Projection{Fields: []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "REF_OI", "OFFSET", "LENGTH"}, Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION"}, {Column: "SEQ_NUM"}}}
			for _, owner := range batch {
				if predicate := messageOwnerPredicate(owner.OI, owner.Version); len(predicate) > 0 {
					projection.Any = append(projection.Any, predicate)
				}
			}
			if len(projection.Any) == 0 {
				continue
			}
			rows, err := s.functionRelationRows(ctx, table, projection)
			if err != nil {
				return result, "", err
			}
			for _, row := range rows {
				values := map[string]int64{}
				for _, field := range projection.Fields {
					if row.Stored(field).IsNull() && field != "OWNER_OI" && field != "OWNER_VERSION" {
						continue
					}
					value, err := strconv.ParseInt(row.Text(field), 10, 64)
					if err != nil {
						return result, "", err
					}
					values[field] = value
				}
				key := RepositoryObjectVersion{Table: owners[0].Table, OI: values["OWNER_OI"], Version: values["OWNER_VERSION"]}
				result[key] = append(result[key], codeNameReference{OI: values["REF_OI"], Offset: values["OFFSET"], Length: values["LENGTH"]})
			}
			continue
		}

		projection := rowstore.Projection{Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION"}, {Column: "SEQ_NUM"}}}
		for _, owner := range batch {
			projection.Any = append(projection.Any, messageOwnerPredicate(owner.OI, owner.Version))
		}
		if ownerTN {
			projection.Predicate = rowstore.Predicate{{Column: "OWNER_TN", Values: functionValues([]int64{35})}}
		}
		rows, _, err := s.readModel.CodeReferenceRows(ctx, table, projection)
		if err != nil {
			return result, "", err
		}
		for _, row := range rows {
			key := RepositoryObjectVersion{Table: owners[0].Table, OI: parseInt(row.Text("OWNER_OI")), Version: parseInt(row.Text("OWNER_VERSION"))}
			result[key] = append(result[key], codeNameReference{OI: parseInt(row.Text("REF_OI")), Offset: parseInt(row.Text("OFFSET")), Length: parseInt(row.Text("LENGTH"))})
		}
	}
	return result, "", nil
}

// repositoryCodeNameFixups keeps this post-fetch repair separate from raw
// database views. No source or reference row is ever written back.
func (s Store) repositoryCodeNameFixups(ctx context.Context, table string, owners []RepositoryObjectVersion, sourceRows []map[string]string, bodyColumn string) (map[RepositoryObjectVersion]RepositoryCode, error) {
	result := map[RepositoryObjectVersion]RepositoryCode{}
	wanted := repositoryObjectVersionSet(owners)
	owners = nil
	var eligibleRows []map[string]string
	for _, row := range sourceRows {
		key := RepositoryObjectVersion{Table: table, OI: parseInt(row["OI"]), Version: parseInt(row["VERSION"])}
		if !wanted[key] {
			continue
		}
		result[key] = RepositoryCode{Text: normalizeRepositoryStoredSource(row[bodyColumn])}
		// FixupNames returns immediately on empty source; callers gate on the formula
		// flag: VALCALCMETHOD 1/2, or 4/6 with source.
		if row[bodyColumn] == "" {
			continue
		}
		if table == "E_VARIABLE" {
			method, err := strconv.ParseInt(row["VALCALCMETHOD"], 10, 64)
			if err != nil {
				result[key] = RepositoryCode{UnavailableReason: "name fixup: VALCALCMETHOD was not read"}
				continue
			}
			if method != 1 && method != 2 && method != 4 && method != 6 {
				continue
			}
		}
		owners = append(owners, key)
		eligibleRows = append(eligibleRows, row)
	}
	if len(owners) == 0 {
		return result, nil
	}
	varTable, funcTable := "EFUNC_X_VAR", "EFUNC_X_FUNC"
	if table == "E_VARIABLE" {
		varTable, funcTable = "E_VAR_X_E_VAR", "E_VAR_X_FUNC"
	}
	variables, reason, err := s.repositoryCodeReferences(ctx, varTable, owners, table == "E_VARIABLE")
	if err != nil {
		return result, err
	}
	functions, functionReason, err := s.repositoryCodeReferences(ctx, funcTable, owners, false)
	if err != nil {
		return result, err
	}
	if reason == "" {
		reason = functionReason
	}
	// Identity resolution and explicit names are shared across this bounded
	// population, not one whole-table lookup for every occurrence.
	variableNames, err := s.codeReferenceNames(ctx, "E_VARIABLE", variables)
	if err != nil {
		return result, err
	}
	functionNames, err := s.codeReferenceNames(ctx, "EFUNCTION", functions)
	if err != nil {
		return result, err
	}
	folders, err := s.codeScopeFolders(ctx, eligibleRows, variableNames, functionNames)
	if err != nil {
		return result, err
	}
	for _, row := range eligibleRows {
		key := RepositoryObjectVersion{Table: table, OI: parseInt(row["OI"]), Version: parseInt(row["VERSION"])}
		code := RepositoryCode{UnavailableReason: reason}
		if reason != "" {
			result[key] = code
			continue
		}
		preserve := true
		if table == "EFUNCTION" {
			n, parseErr := strconv.ParseInt(row["EFUNCTIONTYPE"], 10, 64)
			if parseErr != nil {
				code.UnavailableReason = "name fixup: EFUNCTIONTYPE was not read"
				result[key] = code
				continue
			}
			preserve = n == 0
		}
		v, f := append([]codeNameReference(nil), variables[key]...), append([]codeNameReference(nil), functions[key]...)
		if _, read := row["FOLDER_OI"]; !read && len(v)+len(f) > 0 {
			code.UnavailableReason = "name fixup: owner FOLDER_OI was not read"
			result[key] = code
			continue
		}
		ownerFolder := parseInt(row["FOLDER_OI"])
		for _, group := range []struct {
			refs    []codeNameReference
			catalog codeNameCatalog
		}{{v, variableNames}, {f, functionNames}} {
			for i := range group.refs {
				target := group.catalog.targets[group.refs[i].OI]
				name, err := explicitCodeName(target, group.catalog.matches[target.name], ownerFolder, folders)
				if err != nil {
					code.UnavailableReason = err.Error()
					break
				}
				group.refs[i].Name = name
			}
			if code.UnavailableReason != "" {
				break
			}
		}
		if code.UnavailableReason != "" {
			result[key] = code
			continue
		}
		var text string
		var fixErr error
		if table == "EFUNCTION" {
			text, fixErr = descriptionFunctionScalars(row).EffectiveSource(bodyColumn, modelCodeReferences(v), modelCodeReferences(f))
		} else {
			text, fixErr = fixupCodeNames(row[bodyColumn], v, f, preserve)
			text = normalizeRepositoryStoredSource(text)
		}
		if fixErr != nil {
			code.UnavailableReason = fixErr.Error()
		} else {
			code.Text = text
		}
		result[key] = code
	}
	return result, nil
}

// codeReferenceNames resolves recorded OIs in the store's selected mode.
// Explicit/scoped spelling is applied separately for each owner's scope.
func (s Store) codeReferenceNames(ctx context.Context, table string, refs map[RepositoryObjectVersion][]codeNameReference) (codeNameCatalog, error) {
	var ois []int64
	for _, group := range refs {
		for _, ref := range group {
			ois = append(ois, ref.OI)
		}
	}
	result := codeNameCatalog{targets: map[int64]codeNameTarget{}}
	if len(ois) == 0 {
		return result, nil
	}
	columns, err := s.tableColumnSet(ctx, table)
	if err != nil {
		return result, err
	}
	for _, column := range []string{"OI", "VERSION", "NAME", "FOLDER_OI"} {
		if !columns[column] {
			return result, nil
		}
	}
	sort.Slice(ois, func(i, j int) bool { return ois[i] < ois[j] })
	versions, err := s.latestVersions(ctx, table, ois, s.mode)
	if err != nil {
		return result, err
	}
	rows, err := s.rowsByObjectVersion(ctx, table, "OI, VERSION, NAME, FOLDER_OI", versions)
	if err != nil {
		return result, err
	}
	for oi, row := range rows {
		result.targets[oi] = codeNameTarget{name: row["NAME"], folder: parseInt(row["FOLDER_OI"])}
	}
	result.matches, err = s.codeNameCandidates(ctx, table, result.targets)
	return result, err
}

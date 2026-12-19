package exstream

import (
	"context"
	"fmt"
	"sort"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// A manager's duplicate-name count is a count of current identities, not of
// historical versions with the same name. Read only candidate names used by
// this population, then resolve their current versions in the selected mode.
type codeNameTarget struct {
	name   string
	folder int64
}

type codeNameCatalog struct {
	targets map[int64]codeNameTarget
	matches map[string][]codeNameTarget
}

func (s Store) codeNameCandidates(ctx context.Context, table string, targets map[int64]codeNameTarget) (map[string][]codeNameTarget, error) {
	seen := map[string]bool{}
	var names []string
	for _, target := range targets {
		if target.name != "" && !seen[target.name] {
			seen[target.name] = true
			names = append(names, target.name)
		}
	}
	sort.Strings(names)
	var ois []int64
	for start := 0; start < len(names); start += s.batchSize() {
		if s.readModel == nil {
			return nil, fmt.Errorf("code name candidates require the shared read model")
		}
		candidates, _, err := s.readModel.VersionNameCandidates(ctx, table, names[start:min(start+s.batchSize(), len(names))])
		if err != nil {
			return nil, err
		}
		ois = append(ois, candidates...)
	}
	sort.Slice(ois, func(i, j int) bool { return ois[i] < ois[j] })
	versions, err := s.latestVersions(ctx, table, ois, s.mode)
	if err != nil {
		return nil, err
	}
	rows, err := s.rowsByObjectVersion(ctx, table, "OI, VERSION, NAME, FOLDER_OI", versions)
	if err != nil {
		return nil, err
	}
	result := map[string][]codeNameTarget{}
	for _, row := range rows {
		if seen[row["NAME"]] {
			result[row["NAME"]] = append(result[row["NAME"]], codeNameTarget{name: row["NAME"], folder: parseInt(row["FOLDER_OI"])})
		}
	}
	return result, nil
}

// Projection adapters retain private catalog shapes; the shared model owns
// scope qualification and source semantics for both readers.
func explicitCodeName(target codeNameTarget, matches []codeNameTarget, owner int64, folders map[int64]codeScopeFolder) (string, error) {
	selected := designmodel.CodeNameTarget{Name: target.name, Folder: target.folder}
	candidates := make([]designmodel.CodeNameTarget, len(matches))
	for i, match := range matches {
		candidates[i] = designmodel.CodeNameTarget{Name: match.name, Folder: match.folder}
	}
	return designmodel.ExplicitCodeName(selected, candidates, owner, modelCodeScopeFolders(folders))
}

type codeScopeFolder struct {
	name   string
	parent int64
}

func modelCodeScopeFolders(folders map[int64]codeScopeFolder) map[int64]designmodel.CodeScopeFolder {
	result := make(map[int64]designmodel.CodeScopeFolder, len(folders))
	for oi, folder := range folders {
		result[oi] = designmodel.CodeScopeFolder{Name: folder.name, Parent: folder.parent}
	}
	return result
}

// Read only scopes used by duplicate-name references and their ancestors.
// No full FOLDER inventory or per-occurrence database lookup is needed.
func (s Store) codeScopeFolders(ctx context.Context, sourceRows []map[string]string, catalogs ...codeNameCatalog) (map[int64]codeScopeFolder, error) {
	pending := map[int64]bool{}
	for _, catalog := range catalogs {
		for _, target := range catalog.targets {
			if len(catalog.matches[target.name]) > 1 {
				pending[target.folder] = true
			}
		}
	}
	if len(pending) == 0 {
		return nil, nil
	}
	exists, err := s.tableExists(ctx, "FOLDER")
	if err != nil || !exists {
		return nil, err
	}
	columns, err := s.tableColumnSet(ctx, "FOLDER")
	if err != nil {
		return nil, err
	}
	for _, column := range []string{"OI", "NAME", "FOLDER_OI"} {
		if !columns[column] {
			return nil, nil
		}
	}
	for _, row := range sourceRows {
		pending[parseInt(row["FOLDER_OI"])] = true
	}
	result := map[int64]codeScopeFolder{}
	loaded := map[int64]bool{0: true}
	for len(pending) > 0 {
		var ois []int64
		for oi := range pending {
			if !loaded[oi] {
				ois = append(ois, oi)
				loaded[oi] = true
			}
		}
		pending = map[int64]bool{}
		sort.Slice(ois, func(i, j int) bool { return ois[i] < ois[j] })
		for start := 0; start < len(ois); start += s.batchSize() {
			rows, err := s.sourceMetadataRows(ctx, "FOLDER", rowstore.Projection{Fields: []string{"OI", "NAME", "FOLDER_OI"}, Predicate: rowstore.Predicate{{Column: "OI", Values: functionValues(ois[start:min(start+s.batchSize(), len(ois))])}}, Order: []rowstore.OrderTerm{{Column: "OI"}}})
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				oi, parent := parseInt(row["OI"]), parseInt(row["FOLDER_OI"])
				result[oi] = codeScopeFolder{name: row["NAME"], parent: parent}
				if !loaded[parent] {
					pending[parent] = true
				}
			}
		}
	}
	return result, nil
}

package exstream

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

// latestVersions caches only selected identity/version evidence per Store.
// The shared read model owns selection and identity rules; adapters own the
// portable aggregate. Exact history readers stay separate from selection rules.
func (s Store) latestVersions(ctx context.Context, table string, ois []int64, mode string) (map[int64]int64, error) {
	result := map[int64]int64{}
	if len(ois) == 0 {
		return result, nil
	}
	exists, err := s.tableExists(ctx, table)
	if err != nil || !exists {
		return result, err
	}
	var pending []int64
	seen := map[int64]bool{}
	for _, oi := range ois {
		if oi == 0 || seen[oi] {
			continue
		}
		seen[oi] = true
		if version, cached := s.cachedLatestVersion(table, oi, mode); cached {
			if version != 0 {
				result[oi] = version
			}
			continue
		}
		pending = append(pending, oi)
	}
	if len(pending) == 0 {
		return result, nil
	}
	if s.readModel == nil {
		return result, fmt.Errorf("selected versions require the shared read model")
	}
	selection := designmodel.SelectLatest
	if mode == "approved" {
		selection = designmodel.SelectApprovedStrict
	}
	for start := 0; start < len(pending); start += s.batchSize() {
		end := min(start+s.batchSize(), len(pending))
		batch := pending[start:end]
		rows, _, err := s.readModel.SelectedVersions(ctx, designmodel.SelectedVersionSpec{Table: strings.ToUpper(table), HasVersion: true, HasStatus: true}, batch, selection)
		if err != nil {
			return result, err
		}
		for _, row := range rows {
			if row.Version != nil {
				result[row.OI] = *row.Version
			}
		}
		// Zero is the cached-absence sentinel, not a stored row image.
		for _, oi := range batch {
			s.cacheLatestVersion(table, oi, mode, result[oi])
		}
	}
	return result, nil
}

func (s Store) cachedLatestVersion(table string, oi int64, mode string) (int64, bool) {
	if s.cache == nil || s.cache.latestVersions == nil {
		return 0, false
	}
	version, ok := s.cache.latestVersions[latestVersionKey(table, oi, mode)]
	return version, ok
}

func (s Store) cacheLatestVersion(table string, oi int64, mode string, version int64) {
	if s.cache == nil {
		return
	}
	if s.cache.latestVersions == nil {
		s.cache.latestVersions = map[string]int64{}
	}
	s.cache.latestVersions[latestVersionKey(table, oi, mode)] = version
}

func latestVersionKey(table string, oi int64, mode string) string {
	return strings.ToUpper(table) + ":" + mode + ":" + strconv.FormatInt(oi, 10)
}

// rowsByObjectVersion reads whole rows for objects whose version has already
// been resolved, in bounded batches, and hands each row back keyed by OI.
//
// It is the second half of the pattern above: latestVersions settles which
// version, this reads that version's row. The select list stays the caller's,
// because the columns a read needs are the read's own business.
func (s Store) rowsByObjectVersion(ctx context.Context, table, selects string, versions map[int64]int64) (map[int64]map[string]string, error) {
	result := map[int64]map[string]string{}
	if len(versions) == 0 {
		return result, nil
	}
	owners := make([]objectVersion, 0, len(versions))
	for oi, version := range versions {
		if oi == 0 || version == 0 {
			continue
		}
		owners = append(owners, objectVersion{OI: oi, Version: version})
	}
	sortObjectVersions(owners)
	rows, err := s.rowsByObjectVersions(ctx, table, selects, owners)
	if err != nil {
		return result, err
	}
	for _, owner := range owners {
		row, held := rows[objectVersionKey(owner.OI, owner.Version)]
		if !held {
			continue
		}
		if _, held := result[owner.OI]; !held {
			result[owner.OI] = row
		}
	}
	return result, nil
}

// rowsByObjectVersions is rowsByObjectVersion for the reads that mean more than
// one version of the same object at once, so the answer is keyed by identity
// and version rather than by identity alone.
func (s Store) rowsByObjectVersions(ctx context.Context, table, selects string, owners []objectVersion) (map[string]map[string]string, error) {
	result := map[string]map[string]string{}
	if len(owners) == 0 {
		return result, nil
	}
	if strings.EqualFold(table, "DOCUMENT") {
		fields := strings.Split(selects, ",")
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		docs, err := s.documentRows(ctx, fields, owners)
		if err != nil {
			return result, err
		}
		for _, doc := range docs {
			row := map[string]string{}
			for _, field := range fields {
				row[field] = doc.Text(field)
			}
			key := objectVersionKey(doc.Integer("OI"), doc.Integer("VERSION"))
			if _, held := result[key]; !held {
				result[key] = row
			}
		}
		return result, nil
	}
	owners = uniqueObjectVersions(owners)
	sortObjectVersions(owners)
	for start := 0; start < len(owners); start += s.batchSize() {
		end := min(start+s.batchSize(), len(owners))
		if strings.EqualFold(table, "EFUNCTION") || strings.EqualFold(table, "LIBRARYRULE") || strings.EqualFold(table, "OUTPUT_QUEUE") {
			read := s.functionRows
			if strings.EqualFold(table, "LIBRARYRULE") {
				read = s.libraryRuleRows
			} else if strings.EqualFold(table, "OUTPUT_QUEUE") {
				read = s.outputQueueRows
			}
			rows, err := s.projectedExactRows(ctx, selects, owners[start:end], read)
			if err != nil {
				return result, err
			}
			for key, row := range rows {
				if _, held := result[key]; !held {
					result[key] = row
				}
			}
			continue
		}
		if strings.EqualFold(table, "MESSAGE") {
			rows, err := s.messageExactRows(ctx, selects, owners[start:end])
			if err != nil {
				return result, err
			}
			for key, row := range rows {
				if _, held := result[key]; !held {
					result[key] = row
				}
			}
			continue
		}
		if strings.EqualFold(table, "APPLICATION") {
			if s.readModel == nil {
				return result, fmt.Errorf("application reads require the shared read model")
			}
			var pairs []designmodel.ObjectVersion
			for _, owner := range owners[start:end] {
				if owner.OI == 0 || owner.Version == 0 || owner.OI < math.MinInt32 || owner.OI > math.MaxInt32 || owner.Version < math.MinInt32 || owner.Version > math.MaxInt32 {
					continue
				}
				pairs = append(pairs, designmodel.ObjectVersion{OI: int32(owner.OI), Version: int32(owner.Version)})
			}
			fields := strings.Split(selects, ",")
			for i := range fields {
				fields[i] = strings.TrimSpace(fields[i])
			}
			apps, _, err := s.readModel.ApplicationRows(ctx, fields, pairs)
			if err != nil {
				return result, err
			}
			for _, app := range apps {
				row := map[string]string{}
				for _, field := range fields {
					row[field] = app.Text(field)
				}
				key := objectVersionKey(app.Integer("OI"), app.Integer("VERSION"))
				if _, held := result[key]; !held {
					result[key] = row
				}
			}
			continue
		}
		if strings.EqualFold(table, "SECTION") {
			fields := strings.Split(selects, ",")
			for i := range fields {
				fields[i] = strings.TrimSpace(fields[i])
			}
			sections, err := s.sectionRows(ctx, fields, owners[start:end])
			if err != nil {
				return result, err
			}
			for _, section := range sections {
				row := map[string]string{}
				for _, field := range fields {
					row[field] = section.Text(field)
					if hint := section.Stored(field).ReadText(); hint != "" {
						row[field] = hint
					}
				}
				key := objectVersionKey(section.Integer("OI"), section.Integer("VERSION"))
				if _, held := result[key]; !held {
					result[key] = row
				}
			}
			continue
		}
		rows, err := s.projectedExactRows(ctx, selects, owners[start:end], func(ctx context.Context, projection rowstore.Projection) ([]map[string]string, error) {
			return s.sourceMetadataRows(ctx, table, projection)
		})
		if err != nil {
			return result, err
		}
		for key, row := range rows {
			if _, held := result[key]; !held {
				result[key] = row
			}
		}
	}
	return result, nil
}

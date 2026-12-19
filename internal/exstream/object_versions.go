package exstream

import (
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

// ObjectVersion is one stored version of one object of a registered kind. Every
// versioned object table stores its versions with the same header an application
// stores, so this published view is the application history view with the kind
// named: version and status, edit stamps, check-out state and folder. A history
// arrives with each object's oldest stored VERSION first, and with one object's
// versions kept together when a NAME belongs to several objects.
type ObjectVersion struct {
	Kind string `json:"kind"`
	ApplicationVersion
}

// ObjectVersions reads every stored version of the object one argument names in
// one registered kind, exactly the way app versions reads an application's: the
// stored NAME decides first, by selecting every identity of that kind that has
// carried that NAME, and the argument's OI answers only when no row of that kind
// carries the NAME. The result is the whole history, so an identity with one
// stored version is reported with its stamps rather than refused, and an
// identity renamed between versions keeps the versions it stored under the old
// spelling.
func (s Store) ObjectVersions(ctx context.Context, model *designmodel.Model, identity designmodel.KindIdentity, argument string) ([]ObjectVersion, designmodel.LoadStats, error) {
	rows, stats, err := kindHistories(ctx, model, identity, argument)
	if err != nil {
		return nil, stats, err
	}
	if len(rows) == 0 {
		return nil, stats, notFoundf("%s %q not found", identity.Kind, argument)
	}
	items := make([]ObjectVersion, 0, len(rows))
	for _, row := range rows {
		items = append(items, ObjectVersion{Kind: identity.Kind, ApplicationVersion: projectApplicationVersion(row.Scalars())})
	}
	items, folderStats := s.WithReadModel(model).withObjectVersionFolderPaths(ctx, items)
	mergeReadStats(&stats, folderStats)
	return items, stats, nil
}

// kindHistories selects the identity one argument names and returns its stored
// versions, naming the identity the way every command of this build names it.
//
// An exact stored NAME decides first, so an object named "6" answers with that
// name's history, not with the history of OI 6. That NAME selects identities
// rather than rows, so an object renamed between versions still answers with
// every version it stores, and a NAME several objects share answers with each
// identity's whole history. Only when no row carries that NAME does the
// argument's OI select the identity, which is how app describe, app graph, app
// state and app diff already read the same argument, and the only way to read
// the history of an object whose name a second object shares.
//
// A name miss on an argument that names no OI - zero, a negative, a number the
// stored OI column cannot hold, or an OI no row has - returns no rows, so the
// caller gives its not-found answer.
func kindHistories(ctx context.Context, model *designmodel.Model, identity designmodel.KindIdentity, argument string) ([]designmodel.KindVersionHeader, designmodel.LoadStats, error) {
	if model == nil {
		return nil, designmodel.LoadStats{}, nil
	}
	rows, stats, err := model.KindVersionsByName(ctx, identity, argument)
	if err != nil || len(rows) > 0 {
		return rows, stats, err
	}
	oi, ok := argumentOISelector(argument)
	if !ok {
		return rows, stats, nil
	}
	byOI, oiStats, err := model.KindVersionsByOI(ctx, identity, oi)
	if err != nil {
		return nil, stats, err
	}
	mergeReadStats(&stats, oiStats)
	return byOI, stats, nil
}

// withObjectVersionFolderPaths resolves each stored version's folder through the
// shared folder inventory, the same enrichment app versions applies. The
// inventory is cached, so a whole history costs one folder read.
func (s Store) withObjectVersionFolderPaths(ctx context.Context, items []ObjectVersion) ([]ObjectVersion, designmodel.LoadStats) {
	folders, stats, err := s.folderInventory(ctx)
	if err != nil || len(folders) == 0 {
		return items, stats
	}
	for i := range items {
		folderOI, err := strconv.ParseInt(items[i].FolderOI, 10, 64)
		if err != nil || folderOI == 0 {
			continue
		}
		items[i].FolderPath = resolveFolderPath(folders, folderOI)
		items[i].Folder = folderObjectRef(folders, folderOI)
	}
	return items, stats
}

// argumentOISelector reads the positive object OI an argument spells in decimal,
// and accepts nothing the stored OI column can hold.
func argumentOISelector(argument string) (int32, bool) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(argument), 10, 64)
	if err != nil || parsed <= 0 || parsed > math.MaxInt32 {
		return 0, false
	}
	return int32(parsed), true
}

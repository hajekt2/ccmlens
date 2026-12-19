package cli

import (
	"sort"
	"strings"

	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

func newObjectVersionsCommand() *cobra.Command {
	return newObjectVersionsCommandWith(database.Open)
}

func newObjectVersionsCommandWith(open func(config.DatabaseProfile) (*database.Client, error)) *cobra.Command {
	var kind string
	cmd := &cobra.Command{
		Use:   "versions <name-or-oi>",
		Short: "List every stored version of one object of one kind",
		Long: `List every stored version of one object, oldest stored VERSION first.

The object is named the way every object command names it: its stored NAME, or
its OI when no object of that kind carries that NAME. The NAME selects the
identities that have carried it, so a renamed object answers with the versions it
stored under its earlier name as well, and a NAME that several objects of that
kind share answers with each object's versions kept together in OI order. Each
entry carries the same version header app versions lists for an application -
version, status, edit stamps, check-out state and folder - because every
versioned object table stores its versions with that header.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			identity, err := objectVersionIdentity(kind)
			if err != nil {
				return err
			}
			app, client, err := openConfiguredDatabaseWith(cmd, func(profile config.DatabaseProfile) (*database.Client, error) {
				// Scope the Access connection policy to this command only. Folder
				// enrichment starts after the model releases its transaction.
				return open(singleConnectionAccessProfile(profile))
			})
			if err != nil {
				return err
			}
			defer client.Close()
			ctx, cancel := commandContext(cmd, app)
			defer cancel()
			model, err := newReadModel(ctx, client)
			if err != nil {
				return err
			}
			store := exstream.NewStore(client, app.Config.ActiveProfile.Schema).WithReadModel(model)
			items, _, err := store.ObjectVersions(ctx, model, identity, args[0])
			if err != nil {
				return err
			}
			return writePayload(cmd.OutOrStdout(), app.Config.Output, KindObjectVersions, items, objectVersionsTable(items), app.Version)
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "object kind ("+strings.Join(objectVersionKinds(), ", ")+")")
	_ = cmd.MarkFlagRequired("kind")
	return cmd
}

// objectVersionKinds lists the kinds whose history this command can read. The
// kind registry is what maps a kind onto a physical object table, so its entries
// are the answer and a new versioned kind needs no change here.
func objectVersionKinds() []string {
	identities := designmodel.KindIdentityRegistry()
	kinds := make([]string, 0, len(identities))
	for _, identity := range identities {
		kinds = append(kinds, identity.Kind)
	}
	sort.Strings(kinds)
	return kinds
}

// objectVersionIdentity resolves --kind to the registered versioned identity
// whose table stores the history. A kind the registry has no entry for is
// refused by that cause: it is what a versionless family such as folder, style
// or font is, and an empty answer would read as an object with no versions.
func objectVersionIdentity(kind string) (designmodel.KindIdentity, error) {
	if identity, ok := designmodel.KindIdentityForKind(strings.ToLower(strings.TrimSpace(kind))); ok {
		return identity, nil
	}
	return designmodel.KindIdentity{}, usageErrorf("object kind %q has no registered versioned object table, so it has no stored versions to list; the versioned kinds are %s", kind, strings.Join(objectVersionKinds(), ", "))
}

func objectVersionsTable(items []exstream.ObjectVersion) output.Table {
	rows := make([][]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, []string{
			item.Kind,
			item.Name,
			intString(item.OI),
			displayVersionString(item.DisplayVersion, item.Version),
			item.StatusLabel,
			countString(item.Status),
			item.FolderOI,
			item.FolderPath,
			item.CheckoutUser,
			item.LastEdited,
		})
	}
	return output.Table{
		Columns: []string{"KIND", "NAME", "OI", "VERSION", "STATUS", "STATUS_CODE", "FOLDER_OI", "FOLDER_PATH", "CHECKOUT_USER", "LAST_EDITED"},
		Rows:    rows,
	}
}

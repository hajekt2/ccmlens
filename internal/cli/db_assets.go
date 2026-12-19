package cli

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

func newDBAssetsCommand() *cobra.Command {
	var kind string
	cmd := &cobra.Command{
		Use:   "assets",
		Short: "Inventory standalone image resources",
		Long: `Inventory the raw image resources stored outside proprietary CONTENT
payloads. The inventory hashes bytes without changing them and reports standard
image metadata only when the header proves it. Use db assets extract for one
exact (kind, OI, VERSION) resource.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if _, err := exstream.NormalizeAssetKind(kind); err != nil {
				return usageError(err)
			}
			return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) (exstream.AssetInventory, output.Table, error) {
				inventory, err := store.AssetInventory(ctx, kind)
				if err != nil {
					return exstream.AssetInventory{}, output.Table{}, err
				}
				return inventory, repoAssetsTable(inventory), nil
			}, func(app *App, inventory exstream.AssetInventory, table output.Table) error {
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindDBAssets, inventory, table, app.Version)
			})
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "only inventory original-image or libcomp-thumbnail")
	cmd.AddCommand(newDBAssetsExtractCommand())
	return cmd
}

func newDBAssetsExtractCommand() *cobra.Command {
	var outPath string
	cmd := &cobra.Command{
		Use:   "extract <kind> <oi> <version>",
		Short: "Extract one standalone image resource without changing its bytes",
		Long: `Extract one exact standalone image resource. The output path is
required, existing paths are never overwritten, and binary bytes are never
written to standard output.`,
		Args: cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind, err := exstream.NormalizeAssetKind(args[0])
			if err != nil || kind == "" {
				if err == nil {
					err = fmt.Errorf("asset kind is required")
				}
				return usageError(err)
			}
			if strings.TrimSpace(outPath) == "" {
				return usageErrorf("--out is required for binary extraction")
			}
			oi, err := parsePositiveAssetID("OI", args[1])
			if err != nil {
				return usageError(err)
			}
			version, err := parsePositiveAssetID("VERSION", args[2])
			if err != nil {
				return usageError(err)
			}
			app, client, err := openConfiguredDatabase(cmd)
			if err != nil {
				return err
			}
			defer client.Close()
			if err := rejectSQLiteAssetDatabaseAlias(app.Config.ActiveProfile, outPath); err != nil {
				return usageError(err)
			}
			ctx, cancel := commandContext(cmd, app)
			defer cancel()
			store, err := newReadStore(ctx, client, app.Config.ActiveProfile.Schema)
			if err != nil {
				return err
			}
			record, data, err := store.ReadAsset(ctx, kind, oi, version)
			if err != nil {
				return err
			}
			if record.PayloadStatus == "null" {
				return fmt.Errorf("asset %s OI %d VERSION %d has a NULL payload; no output was written", kind, oi, version)
			}
			if err := writeAssetBytes(outPath, data); err != nil {
				return err
			}
			result := exstream.AssetExtraction{Asset: record, OutputPath: outPath, BytesWritten: int64(len(data))}
			return writePayload(cmd.OutOrStdout(), app.Config.Output, KindDBAssetsExtract, result, repoAssetExtractionTable(result), app.Version)
		},
	}
	cmd.Flags().StringVar(&outPath, "out", "", "required output path; existing files are never overwritten")
	return cmd
}

func parsePositiveAssetID(label, raw string) (int64, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", label)
	}
	return value, nil
}

func writeAssetBytes(path string, data []byte) error {
	parent := filepath.Dir(path)
	if parent != "." {
		if err := os.MkdirAll(parent, 0o700); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("write %s: output already exists", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect output %s: %w", path, err)
	}
	temp, err := os.CreateTemp(parent, "."+filepath.Base(path)+"-*")
	if err != nil {
		return fmt.Errorf("create temporary output for %s: %w", path, err)
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return fmt.Errorf("protect temporary output for %s: %w", path, err)
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("write temporary output for %s: %w", path, err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync temporary output for %s: %w", path, err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary output for %s: %w", path, err)
	}
	if err := os.Link(tempPath, path); err != nil {
		if _, statErr := os.Lstat(path); statErr == nil {
			return fmt.Errorf("write %s: output already exists", path)
		}
		return fmt.Errorf("publish output %s atomically: %w", path, err)
	}
	return nil
}

func rejectSQLiteAssetDatabaseAlias(profile config.DatabaseProfile, outputPath string) error {
	if profile.Driver != "sqlite" {
		return nil
	}
	dsn := strings.TrimSpace(profile.DSN)
	if !strings.HasPrefix(strings.ToLower(dsn), "file:") {
		return nil
	}
	dsnPath := strings.TrimPrefix(dsn, "file:")
	if query := strings.IndexByte(dsnPath, '?'); query >= 0 {
		dsnPath = dsnPath[:query]
	}
	if decoded, err := url.PathUnescape(dsnPath); err == nil {
		dsnPath = decoded
	}
	if dsnPath == "" || dsnPath == ":memory:" || strings.HasPrefix(dsnPath, "file:") {
		return nil
	}
	if strings.HasPrefix(dsnPath, "//") && !strings.HasPrefix(dsnPath, "///") {
		dsnPath = strings.TrimPrefix(dsnPath, "//")
	}
	dbPath, err := filepath.Abs(dsnPath)
	if err != nil {
		return nil
	}
	outAbs, err := filepath.Abs(outputPath)
	if err != nil {
		return nil
	}
	if filepath.Clean(dbPath) == filepath.Clean(outAbs) {
		return fmt.Errorf("output path must not alias the active SQLite database")
	}
	resolvedDB, err := filepath.EvalSymlinks(dbPath)
	if err != nil {
		return nil
	}
	resolvedOut, err := filepath.EvalSymlinks(outAbs)
	if err == nil && filepath.Clean(resolvedDB) == filepath.Clean(resolvedOut) {
		return fmt.Errorf("output path must not alias the active SQLite database")
	}
	return nil
}

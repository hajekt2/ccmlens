package cli

import (
	"context"
	"strings"

	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

func newContentCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "content",
		Short: "Search and extract decoded repository text",
	}
	cmd.AddCommand(newContentSearchCommand(), newContentExtractCommand(), newContentEncodingCheckCommand())
	return cmd
}

func newContentSearchCommand() *cobra.Command {
	var application, mode, variable string
	var limit int
	var resolveNames bool
	cmd := &cobra.Command{
		Use:   "search [pattern]",
		Short: "Search decoded text and stored function and rule source",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pattern := ""
			if len(args) == 1 {
				pattern = strings.TrimSpace(args[0])
			}
			variable = strings.TrimSpace(variable)
			if (pattern == "") == (variable == "") {
				return usageErrorf("provide exactly one text pattern or --variable")
			}
			if err := validatedMode(mode); err != nil {
				return err
			}
			if limit <= 0 {
				return usageErrorf("limit must be greater than zero")
			}
			options := exstream.ContentSearchOptions{
				Pattern: pattern, Variable: variable, Application: application, Mode: mode, Limit: limit, ResolveNames: resolveNames,
			}
			app, client, err := openConfiguredDatabase(cmd)
			if err != nil {
				return err
			}
			defer client.Close()

			ctx, cancel := commandContext(cmd, app)
			defer cancel()

			store, err := newReadStore(ctx, client, app.Config.ActiveProfile.Schema)
			if err != nil {
				return err
			}
			if !strings.EqualFold(app.Config.Output, "json") {
				// Every other format renders one table from the matches, which that
				// table holds in memory anyway.
				result, err := store.SearchContentWithOptions(ctx, options)
				if err != nil {
					return err
				}
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindContentSearch, result, contentSearchTable(result), app.Version)
			}
			// JSON names summary and scopes before it lists the matches, and a large
			// --limit repeats each match's whole fragment, so the matches go to a
			// spool as they are found and the document is written from the spool.
			return runSpooledAnswer(ctx,
				func(spool *exstream.ContentItemSpool) (exstream.ContentSearchResult, error) {
					if spool == nil {
						return store.SearchContentWithOptions(ctx, options)
					}
					result, err := store.SearchContentStream(ctx, options, spool.Add)
					return result.WithMatchSpool(spool), err
				},
				func(result exstream.ContentSearchResult) error {
					return writePayload(cmd.OutOrStdout(), app.Config.Output, KindContentSearch, result, output.Table{}, app.Version)
				})
		},
	}
	cmd.Flags().StringVar(&application, "app", "", "limit search to one application name or OI")
	cmd.Flags().StringVar(&variable, "variable", "", "find decoded text runs using a variable name or OI")
	cmd.Flags().BoolVar(&resolveNames, "resolve-names", false, "include resolved variable names in returned runs")
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	cmd.Flags().IntVar(&limit, "limit", 100, "maximum number of matches to return")
	return cmd
}

func newContentExtractCommand() *cobra.Command {
	var mode string
	cmd := &cobra.Command{
		Use:   "extract <application>",
		Short: "Extract ordered decoded text from one application",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatedMode(mode); err != nil {
				return err
			}
			app, client, err := openConfiguredDatabase(cmd)
			if err != nil {
				return err
			}
			defer client.Close()

			ctx, cancel := commandContext(cmd, app)
			defer cancel()

			store, err := newReadStore(ctx, client, app.Config.ActiveProfile.Schema)
			if err != nil {
				return err
			}
			if !strings.EqualFold(app.Config.Output, "json") {
				// Every other format renders one table from the items, which that
				// table holds in memory anyway.
				result, err := store.ExtractContent(ctx, args[0], mode)
				if err != nil {
					return err
				}
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindContentExtract, result, contentExtractTable(result), app.Version)
			}
			// JSON names text_items before it lists the items, and one application's
			// items can be the whole document, so they go to a spool as they are
			// decoded and the document is written from the spool.
			return runSpooledAnswer(ctx,
				func(spool *exstream.ContentItemSpool) (exstream.ContentExtractResult, error) {
					if spool == nil {
						return store.ExtractContent(ctx, args[0], mode)
					}
					result, err := store.ExtractContentStream(ctx, args[0], mode, spool.Add)
					return result.WithItemSpool(spool), err
				},
				func(result exstream.ContentExtractResult) error {
					return writePayload(cmd.OutOrStdout(), app.Config.Output, KindContentExtract, result, output.Table{}, app.Version)
				})
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	return cmd
}

// writeAnswer writes the answer and stops waiting for it when the command's context
// ends.
//
// A consumer that stops draining standard output leaves the write blocked in the
// kernel, and a command that is still holding a spool would then wait on that
// consumer for a temporary file's lifetime. Returning the cancellation instead lets
// the process end, and the abandoned write ends with it.
func writeAnswer(ctx context.Context, write func() error) error {
	done := make(chan error, 1)
	go func() {
		done <- write()
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// runSpooledAnswer answers one content command from a spool, and from memory when
// the spool cannot hold the answer.
//
// A spool that opens is not a spool that holds: a temporary directory with a
// size limit or no free space fails a write, and a spool error met while the
// answer is being printed would cut a document short after the command had
// already started it. The spool is therefore finished before the answer starts
// - a failing Add during the walk counts too - and a spool that cannot take the
// answer is dropped: stream is called again with a nil spool and decodes into
// memory, which writes the same bytes.
//
// The dropped spool is closed before the retry rather than at return, so the
// in-memory answer holds no temporary file of decoded design text at all: the
// spool is unlinked at open, and its descriptor is what would keep its bytes
// allocated for the whole second walk. The retry then goes out through writeAnswer
// like every other answer, so a consumer that stops draining the pipe still ends
// the command on an interrupt instead of waiting on the answer for a file's
// lifetime.
//
// A walk that failed on its own account is re-run the same way rather than
// reported twice: the reads are the same reads, so a walk that failed once fails
// again, and the in-memory answer is what a caller wants when the spool was the
// only problem.
func runSpooledAnswer[T any](ctx context.Context, stream func(spool *exstream.ContentItemSpool) (T, error), write func(T) error) error {
	if spool, err := exstream.NewContentItemSpool(); err == nil {
		answer, streamErr := stream(spool)
		if streamErr == nil {
			streamErr = spool.Finish()
		}
		if streamErr == nil {
			// The answer is read from the spool, so it stays open until it has been
			// written.
			defer spool.Close()
			return writeAnswer(ctx, func() error { return write(answer) })
		}
		// Nothing will be read from a spool that could not take the answer, and the
		// retry has to start without it.
		_ = spool.Close()
		if ctx.Err() != nil {
			return streamErr
		}
	}
	answer, err := stream(nil)
	if err != nil {
		return err
	}
	return writeAnswer(ctx, func() error { return write(answer) })
}

func newContentEncodingCheckCommand() *cobra.Command {
	var mode, encoding string
	cmd := &cobra.Command{
		Use:   "encoding-check <application>",
		Short: "Report characters an application uses that its encoding cannot emit",
		Long: "Measure one application's decoded text against the characters a user " +
			"encoding can emit, and report the ones that would be replaced by the " +
			"encoding's substitution sequence in production output.\n\n" +
			"The finding list only covers text this CLI could decode; checked_coverage " +
			"reports that share, and an empty list on a low coverage is not a pass.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatedMode(mode); err != nil {
				return err
			}
			if encoding == "" {
				return usageErrorf("--encoding is required; name a USER_ENCODING object")
			}
			return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) (exstream.ContentEncodingCheckResult, output.Table, error) {
				result, err := store.CheckContentEncoding(ctx, args[0], encoding, mode)
				if err != nil {
					return exstream.ContentEncodingCheckResult{}, output.Table{}, err
				}
				return result, contentEncodingCheckTable(result), nil
			}, func(app *App, result exstream.ContentEncodingCheckResult, table output.Table) error {
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindContentEncodingCheck, result, table, app.Version)
			})
		},
	}
	cmd.Flags().StringVar(&encoding, "encoding", "", "user encoding name or OI to measure the text against")
	cmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	return cmd
}

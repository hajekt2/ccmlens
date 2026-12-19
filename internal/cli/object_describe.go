package cli

import (
	"context"

	"github.com/hajekt2/ccmlens/internal/database"
	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/exstream"
	"github.com/hajekt2/ccmlens/internal/output"
	"github.com/spf13/cobra"
)

func newPageCommand() *cobra.Command {
	return newPageDescribeCommandWith(database.Open)
}

func newSectionCommand() *cobra.Command {
	return newDescribeOnlyCommand("section", "Inspect Exstream section objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.SectionDescription(ctx, name, mode)
	})
}

func newParagraphCommand() *cobra.Command {
	return newDescribeOnlyCommand("paragraph", "Inspect Exstream paragraph objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.ParagraphDescription(ctx, name, mode)
	})
}

func newVariableCommand() *cobra.Command {
	cmd := newVariableDescribeCommandWith(database.Open)
	var mode string
	var limit int
	searchCmd := &cobra.Command{
		Use:   "search <term>",
		Short: "Search Exstream variables by name",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if limit <= 0 {
				return usageErrorf("limit must be greater than zero")
			}
			if err := validatedMode(mode); err != nil {
				return err
			}
			return runReadModelCommand(cmd, func(ctx context.Context, model *designmodel.Model) (exstream.VariableSearchResult, output.Table, error) {
				result, _, err := exstream.SearchVariables(ctx, model, args[0], mode, limit)
				if err != nil {
					return exstream.VariableSearchResult{}, output.Table{}, err
				}
				return result, variableSearchTable(result), nil
			}, func(app *App, result exstream.VariableSearchResult, table output.Table) error {
				return writeBoundedAnswer(cmd, app.Config.Output, KindVariableSearch, result, table, app.Version)
			})
		},
	}
	searchCmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	searchCmd.Flags().IntVar(&limit, "limit", 25, "maximum number of variables to return")
	cmd.AddCommand(searchCmd)
	return cmd
}

func newDataFileCommand() *cobra.Command {
	var offset, limit int
	var field string
	cmd := newDescribeOnlyCommand("datafile", "Inspect Exstream data file objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		if offset < 0 {
			return exstream.ObjectDescription{}, usageErrorf("offset must not be negative")
		}
		if limit <= 0 {
			return exstream.ObjectDescription{}, usageErrorf("limit must be greater than zero")
		}
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		if field != "" {
			return store.DataFileDescriptionField(ctx, name, mode, field, offset, limit)
		}
		return store.DataFileDescriptionPage(ctx, name, mode, offset, limit)
	})
	// Only the data file has a list long enough to page. The layout page is
	// described against the same count it returns, so offset and limit reach
	// every item and truncated/next_offset speak about the page.
	for _, child := range cmd.Commands() {
		if child.Name() != "describe" {
			continue
		}
		child.Flags().IntVar(&offset, "offset", 0, "zero-based layout item to start the page at")
		child.Flags().IntVar(&limit, "limit", 100, "layout items to return in one page")
		child.Flags().StringVar(&field, "field", "", "list only the layout rows one field names: a tag name, a \"layout path/tag\", a \"record:offset\", or a variable name")
	}
	return cmd
}

func newOutputQueueCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("outputqueue", "Inspect Exstream output queue objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.OutputQueueDescription(ctx, name, mode)
	})
	cmd.AddCommand(newOutputConfigurationCommand(true))
	return cmd
}

func newLibraryComponentCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("librarycomponent", "Inspect Exstream library component objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.LibraryComponentDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"library-component"}
	return cmd
}

func newRuleCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("rule", "Inspect Exstream rule objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.RuleDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"usage-rule", "usagerule"}
	return cmd
}

func newFunctionCommand() *cobra.Command {
	return newDescribeOnlyCommand("function", "Inspect Exstream function objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.FunctionDescription(ctx, name, mode)
	})
}

func newFieldCommand() *cobra.Command {
	return newDescribeOnlyCommand("field", "Inspect Exstream form field objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.FieldDescription(ctx, name, mode)
	})
}

func newEditablePropertyCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("editableproperty", "Inspect Exstream editable property objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.EditablePropertyDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"editable-property"}
	return cmd
}

func newHyperlinkAnchorCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("hyperlinkanchor", "Inspect Exstream hyperlink anchor objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.HyperlinkAnchorDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"hyperlink-anchor"}
	return cmd
}

func newStyleSheetCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("stylesheet", "Inspect Exstream style sheet objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.StyleSheetDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"style-sheet"}
	return cmd
}

func newStyleCommand() *cobra.Command {
	return newDescribeOnlyCommand("style", "Inspect Exstream reusable style objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.StyleDescription(ctx, name, mode)
	})
}

func newCascadingStyleSheetCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("cascadingstylesheet", "Inspect Exstream cascading style sheet objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.CascadingStyleSheetDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"cascading-style-sheet"}
	return cmd
}

func newEncodingCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("encoding", "Inspect Exstream character encoding objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.UserEncodingDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"user-encoding", "userencoding"}
	return cmd
}

// newExactModelReadCommand builds a describe command for a family whose typed
// read takes an exact (OI, VERSION). Both inputs are required because the read
// performs no version selection: a caller that omits them would otherwise have
// to guess which stored version answers.
func newExactModelReadCommand(kind, use, short string) *cobra.Command {
	var oi, version int64
	var includeRaw bool
	describeCmd := &cobra.Command{
		Use:   "describe",
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Both inputs are narrowed to the stored identity range here, so
			// an out-of-range value is refused instead of wrapping into a
			// different stored object.
			if _, _, err := exstream.ValidateExactIdentity(oi, version); err != nil {
				return usageError(err)
			}
			return runStoreCommand(cmd, func(ctx context.Context, store exstream.Store) (exstream.ObjectDescription, output.Table, error) {
				result, err := store.ModelReadDescription(ctx, kind, oi, version)
				if err != nil {
					return exstream.ObjectDescription{}, output.Table{}, err
				}
				if !includeRaw {
					result.Columns = nil
				}
				return result, objectDescriptionTable(result), nil
			}, func(app *App, result exstream.ObjectDescription, table output.Table) error {
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindObjectDescribe, result, table, app.Version)
			})
		},
	}
	describeCmd.Flags().Int64Var(&oi, "oi", 0, "stored object OI (required)")
	describeCmd.Flags().Int64Var(&version, "version", 0, "stored object VERSION (required)")
	describeCmd.Flags().BoolVar(&includeRaw, "include-raw", false, "include raw database columns in JSON output")
	_ = describeCmd.MarkFlagRequired("oi")
	_ = describeCmd.MarkFlagRequired("version")
	cmd := &cobra.Command{Use: use, Short: short}
	cmd.AddCommand(describeCmd)
	return cmd
}

func newDictionaryCommand() *cobra.Command {
	return newExactModelReadCommand("dictionary", "dictionary", "Inspect one stored Exstream dictionary at an exact OI and VERSION")
}

func newDLFKeyCommand() *cobra.Command {
	cmd := newExactModelReadCommand("dlf_key", "dlf-key", "Inspect one stored Exstream data-file key at an exact OI and VERSION")
	cmd.Aliases = []string{"dlfkey"}
	return cmd
}

func newEmpowerSettingsCommand() *cobra.Command {
	cmd := newExactModelReadCommand("empower_settings", "empower-settings", "Inspect one stored Exstream Empower settings owner at an exact OI and VERSION")
	cmd.Aliases = []string{"empowersettings"}
	return cmd
}

func newLiveActionCommand() *cobra.Command {
	cmd := newExactModelReadCommand("live_action", "live-action", "Inspect one stored Exstream live action at an exact OI and VERSION")
	cmd.Aliases = []string{"liveaction"}
	return cmd
}

func newLiveToolbarCommand() *cobra.Command {
	cmd := newExactModelReadCommand("live_ctoolbar", "live-toolbar", "Inspect one stored Exstream live toolbar and its buttons at an exact OI and VERSION")
	cmd.Aliases = []string{"livetoolbar"}
	return cmd
}

func newLiveSettingsCommand() *cobra.Command {
	cmd := newExactModelReadCommand("live_settings", "live-settings", "Inspect one stored Exstream live settings owner at an exact OI and VERSION")
	cmd.Aliases = []string{"livesettings"}
	return cmd
}

func newLiveThemeCommand() *cobra.Command {
	cmd := newExactModelReadCommand("live_theme", "live-theme", "Inspect one stored Exstream live theme and its styles at an exact OI and VERSION")
	cmd.Aliases = []string{"livetheme"}
	return cmd
}

func newLiveInterfaceCommand() *cobra.Command {
	cmd := newExactModelReadCommand("live_uinterface", "live-interface", "Inspect one stored Exstream live interface at an exact OI and VERSION")
	cmd.Aliases = []string{"liveinterface"}
	return cmd
}

func newApprovalProcessCommand() *cobra.Command {
	cmd := newExactModelReadCommand("approval_proc", "approval-proc", "Inspect one stored Exstream approval process and its steps at an exact OI and VERSION")
	cmd.Aliases = []string{"approvalproc"}
	return cmd
}

func newColorTableCommand() *cobra.Command {
	cmd := newExactModelReadCommand("color_table", "color-table", "Inspect one stored Exstream color table and its overrides at an exact OI and VERSION")
	cmd.Aliases = []string{"colortable"}
	return cmd
}

func newRegionalSettingsCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("regional-settings", "Inspect Exstream regional settings objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.RegionalSettingsDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"regionalsettings"}
	return cmd
}

func newConnectorCommand() *cobra.Command {
	return newExactModelReadCommand("connector", "connector", "Inspect one stored Exstream connector at an exact OI and VERSION")
}

func newRecipientProfileCommand() *cobra.Command {
	cmd := newExactModelReadCommand("recipient_profile", "recipient-profile", "Inspect one stored Exstream recipient profile and its owned arrays at an exact OI and VERSION")
	cmd.Aliases = []string{"recipientprofile"}
	return cmd
}

func newResourcePackCommand() *cobra.Command {
	cmd := newExactModelReadCommand("resource_pack", "resource-pack", "Inspect one stored Exstream design pack and its owned arrays at an exact OI and VERSION")
	cmd.Aliases = []string{"resourcepack"}
	return cmd
}

func newTagSetCommand() *cobra.Command {
	cmd := newExactModelReadCommand("tag_set", "tag-set", "Inspect one stored Exstream tag set at an exact OI and VERSION")
	cmd.Aliases = []string{"tagset"}
	return cmd
}

func newPaperTypeCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("papertype", "Inspect Exstream paper type objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.PaperTypeDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"paper-type"}
	return cmd
}

func newPageTemplateCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("pagetemplate", "Inspect Exstream page template objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.PageTemplateDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"page-template"}
	return cmd
}

func newTemplateCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("template", "Inspect Exstream template objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.TemplateDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"message-template", "messagetemplate"}
	return cmd
}

func newMetadataCommand() *cobra.Command {
	return newDescribeOnlyCommand("metadata", "Inspect Exstream metadata objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.MetadataDescription(ctx, name, mode)
	})
}

func newBannerPageCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("bannerpage", "Inspect Exstream banner page objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.BannerPageDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"banner-page"}
	return cmd
}

func newOutputDeviceCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("outputdevice", "Inspect Exstream output device objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.OutputDeviceDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"output-device"}
	cmd.AddCommand(newOutputConfigurationCommand(false))
	return cmd
}

func newBinContentCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("bincontent", "Inspect Exstream bin content objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.BinContentDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"bin-content"}
	return cmd
}

func newInserterCommand() *cobra.Command {
	return newDescribeOnlyCommand("inserter", "Inspect Exstream inserter device objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.InserterDescription(ctx, name, mode)
	})
}

func newBarcodeCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("barcode", "Inspect Exstream barcode objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.BarcodeDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"barcode-object"}
	return cmd
}

func newSearchKeyCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("searchkey", "Inspect Exstream search key objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.SearchKeyDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"search-key"}
	return cmd
}

func newDesignLayerCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("designlayer", "Inspect Exstream design layer objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.DesignLayerDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"design-layer"}
	return cmd
}

func newNamedColorCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("namedcolor", "Inspect Exstream named color objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.NamedColorDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"named-color"}
	return cmd
}

func newFontFaceCommand() *cobra.Command {
	cmd := newDescribeOnlyCommand("fontface", "Inspect Exstream font face objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.FontFaceDescription(ctx, name, mode)
	})
	cmd.Aliases = []string{"font-face"}
	return cmd
}

func newCampaignCommand() *cobra.Command {
	return newDescribeOnlyCommand("campaign", "Inspect Exstream campaign objects", func(store exstream.Store, cmd *cobra.Command, name, mode string) (exstream.ObjectDescription, error) {
		app, err := getApp(cmd)
		if err != nil {
			return exstream.ObjectDescription{}, err
		}
		ctx, cancel := commandContext(cmd, app)
		defer cancel()
		return store.CampaignDescription(ctx, name, mode)
	})
}

func newDescribeOnlyCommand(use, short string, describe func(exstream.Store, *cobra.Command, string, string) (exstream.ObjectDescription, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
	}
	var mode string
	var includeRaw bool
	describeCmd := &cobra.Command{
		Use:   "describe <name>",
		Short: "Describe an Exstream " + use + " object",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatedMode(mode); err != nil {
				return err
			}
			return runStoreCommand(cmd, func(_ context.Context, store exstream.Store) (exstream.ObjectDescription, output.Table, error) {
				result, err := describe(store, cmd, args[0], mode)
				if err != nil {
					return exstream.ObjectDescription{}, output.Table{}, err
				}
				if !includeRaw {
					result.Columns = nil
				}
				return result, objectDescriptionTable(result), nil
			}, func(app *App, result exstream.ObjectDescription, table output.Table) error {
				return writePayload(cmd.OutOrStdout(), app.Config.Output, KindObjectDescribe, result, table, app.Version)
			})
		},
	}
	describeCmd.Flags().StringVar(&mode, "mode", "latest", "version selection mode: latest or approved")
	describeCmd.Flags().BoolVar(&includeRaw, "include-raw", false, "include raw database columns in JSON output")
	cmd.AddCommand(describeCmd)
	return cmd
}

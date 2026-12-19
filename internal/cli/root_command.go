package cli

import (
	"context"
	"strings"
	"time"

	"github.com/hajekt2/ccmlens/internal/buildinfo"
	"github.com/hajekt2/ccmlens/internal/config"
	"github.com/hajekt2/ccmlens/internal/logging"
	"github.com/hajekt2/ccmlens/internal/version"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func NewRootCommand(info version.Info) *cobra.Command {
	opts := rootOptions{}
	v := viper.New()

	var rootCmd *cobra.Command
	rootCmd = &cobra.Command{
		Use:   buildinfo.DesignTool,
		Short: "Inspect OpenText Exstream design repository databases",
		Long: buildinfo.DesignTool + ` reads Design repository databases on SQL Server, SQLite, and
Access or SQL Server through ODBC. It reports applications, documents, pages,
sections, paragraphs, variables, rules, output queues, data files, and
correspondence wording, and emits the shared design-state document.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Annotations[helpOnlyAnnotation] == "true" {
				return nil
			}
			if err := config.ValidateRuntimeOptions(strings.ToLower(opts.output), opts.timeout, strings.ToLower(opts.logLevel)); err != nil {
				return usageError(err)
			}
			// html is the diff's review page and nothing else's. It is refused
			// here, before a database is opened, so a misspelt intent costs a
			// usage error rather than a full read; internal/output refuses it
			// again at the output writer for any command that reaches it. The flags
			// are judged as they resolve, so --json --output html is the json
			// its shortcut promises rather than a refusal.
			if effectiveOutput(opts) == "html" && !rendersHTML(cmd) {
				return usageErrorf("--output html renders a review page and is accepted by app diff and app state only")
			}
			if cmd == rootCmd || skipsConfig(cmd) {
				return nil
			}

			config.ConfigureViper(v, opts.configFile)
			if err := bindFlags(v, cmd.Root()); err != nil {
				return err
			}

			cfg, err := config.Load(v, opts.configFile != "")
			if err != nil {
				return usageError(err)
			}
			// The same refusal once the config file and the environment have
			// had their say: html can arrive without a flag, and it still owes
			// the reader a usage error rather than a database read that ends at
			// the output writer.
			if cfg.Output == "html" && !rendersHTML(cmd) {
				return usageErrorf("--output html renders a review page and is accepted by app diff and app state only")
			}

			app := &App{
				Config:  cfg,
				Logger:  logging.New(cmd.ErrOrStderr(), cfg.LogLevel),
				Version: info.Complete(),
			}
			ctx := context.WithValue(cmd.Context(), appContextKey{}, app)
			cmd.SetContext(ctx)
			return nil
		},
	}
	rootCmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return usageError(err)
	})

	flags := rootCmd.PersistentFlags()
	flags.StringVar(&opts.configFile, "config", "", "config file path (default: "+config.DefaultConfigPath()+")")
	flags.StringVar(&opts.profile, "profile", "", "database profile name")
	flags.BoolVar(&opts.json, "json", false, "shortcut for --output json")
	flags.StringVar(&opts.output, "output", "table", "output format: table, json, csv, markdown, or html (html: app diff and app state only)")
	flags.DurationVar(&opts.timeout, "timeout", 30*time.Second, "database operation timeout")
	flags.StringVar(&opts.logLevel, "log-level", "info", "log level: debug, info, warn, or error")

	rootCmd.AddCommand(
		newCapabilitiesCommand(info, &opts),
		newConnectCommand(),
		newContractCommand(info, &opts),
		newDBCommand(),
		newAppCommand(),
		newContentCommand(),
		newDocumentCommand(),
		newPageCommand(),
		newSectionCommand(),
		newParagraphCommand(),
		newVariableCommand(),
		newDataFileCommand(),
		newOutputQueueCommand(),
		newLibraryComponentCommand(),
		newRuleCommand(),
		newFunctionCommand(),
		newFieldCommand(),
		newEditablePropertyCommand(),
		newHyperlinkAnchorCommand(),
		newFolderCommand(),
		newStyleSheetCommand(),
		newStyleCommand(),
		newCascadingStyleSheetCommand(),
		newPaperTypeCommand(),
		newEncodingCommand(),
		newRegionalSettingsCommand(),
		newDictionaryCommand(),
		newDLFKeyCommand(),
		newEmpowerSettingsCommand(),
		newLiveActionCommand(),
		newLiveToolbarCommand(),
		newLiveSettingsCommand(),
		newLiveThemeCommand(),
		newLiveInterfaceCommand(),
		newApprovalProcessCommand(),
		newColorTableCommand(),
		newConnectorCommand(),
		newRecipientProfileCommand(),
		newResourcePackCommand(),
		newTagSetCommand(),
		newPageTemplateCommand(),
		newTemplateCommand(),
		newMessageTypeCommand(),
		newMetadataCommand(),
		newNamedFlowCommand(),
		newLanguageCommand(),
		newBannerPageCommand(),
		newOutputDeviceCommand(),
		newBinContentCommand(),
		newInserterCommand(),
		newBarcodeCommand(),
		newSearchKeyCommand(),
		newDesignLayerCommand(),
		newNamedColorCommand(),
		newColorFamilyCommand(),
		newFontCommand(),
		newFontFaceCommand(),
		newCampaignCommand(),
		newContainerLabelCommand(),
		newObjectCommand(),
		newSchemaCommand(),
		newVersionCommand(info, &opts),
	)
	refuseUnknownSubcommands(rootCmd)

	return rootCmd
}

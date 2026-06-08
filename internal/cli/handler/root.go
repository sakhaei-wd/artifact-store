// Package handler contains the Cobra CLI command handlers.
package handler

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/sakhaei-wd/artifact-store/internal/cli"
	"github.com/sakhaei-wd/artifact-store/internal/config"
	minioclient "github.com/sakhaei-wd/artifact-store/internal/minio"
	"github.com/sakhaei-wd/artifact-store/pkg/logger"
)

// rootState holds shared state injected into all sub-commands.
type rootState struct {
	svc *cli.Service
	log *zap.Logger
}

// NewRootCommand builds the root cobra.Command with all sub-commands attached.
func NewRootCommand(version string) *cobra.Command {
	var cfgPath string
	state := &rootState{}

	root := &cobra.Command{
		Use:   "artifact-store",
		Short: "Linux artifact storage service powered by MinIO",
		Long: `artifact-store is a CLI tool for storing, retrieving, and managing
Linux artifacts (binaries, packages, archives, logs) in a MinIO S3-compatible
object storage backend.

It provides integrity verification, full auditability metadata, and concurrent
batch upload support.`,
		Version:          version,
		SilenceUsage:     true,
		SilenceErrors:    true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			// Skip initialisation for the completion and help commands
			if cmd.Name() == "completion" || cmd.Name() == "help" {
				return nil
			}
			return initialise(cmd, cfgPath, state)
		},
	}

	root.PersistentFlags().StringVarP(&cfgPath, "config", "c",
		defaultConfigPath(), "path to configuration file")

	root.AddCommand(
		newPingCommand(state),
		newUploadCommand(state),
		newBatchUploadCommand(state),
		newDownloadCommand(state),
		newListCommand(state),
		newInspectCommand(state),
		newDeleteCommand(state),
		newPresignCommand(state),
		newInitBucketCommand(state),
	)

	return root
}

// initialise loads config, creates the logger and service for the given command.
func initialise(cmd *cobra.Command, cfgPath string, state *rootState) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	log, err := logger.New(cfg.Log.Level, cfg.Log.Format)
	if err != nil {
		return fmt.Errorf("initialising logger: %w", err)
	}
	state.log = log

	store, err := minioclient.New(&cfg.Storage, log)
	if err != nil {
		return fmt.Errorf("connecting to MinIO: %w", err)
	}

	state.svc = cli.NewService(store, cfg, log)
	return nil
}

// defaultConfigPath returns the default config file location.
func defaultConfigPath() string {
	if p := os.Getenv("ARTIFACT_STORE_CONFIG"); p != "" {
		return p
	}
	return "config.yaml"
}

package handler

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/spf13/cobra"

	"github.com/sakhaei-wd/artifact-store/internal/domain"
)

// ─── ping ─────────────────────────────────────────────────────────────────────

func newPingCommand(state *rootState) *cobra.Command {
	return &cobra.Command{
		Use:   "ping",
		Short: "Verify connectivity to the MinIO storage backend",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			if err := state.svc.Ping(ctx); err != nil {
				return fmt.Errorf("storage backend unreachable: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "✓ Storage backend is reachable")
			return nil
		},
	}
}

// ─── init-bucket ──────────────────────────────────────────────────────────────

func newInitBucketCommand(state *rootState) *cobra.Command {
	return &cobra.Command{
		Use:   "init-bucket",
		Short: "Create the artifact bucket if it does not already exist",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()

			if err := state.svc.EnsureBucket(ctx); err != nil {
				return fmt.Errorf("initialising bucket: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "✓ Bucket is ready")
			return nil
		},
	}
}

// ─── upload ───────────────────────────────────────────────────────────────────

func newUploadCommand(state *rootState) *cobra.Command {
	return &cobra.Command{
		Use:     "upload <file>",
		Short:   "Upload a single Linux artifact to storage",
		Args:    cobra.ExactArgs(1),
		Example: "  artifact-store upload ./build/myapp_1.0.0_amd64.deb",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()
			result, err := state.svc.Upload(ctx, args[0])
			if err != nil {
				return err
			}
			printUploadResult(cmd, result)
			return nil
		},
	}
}

// ─── batch-upload ─────────────────────────────────────────────────────────────

func newBatchUploadCommand(state *rootState) *cobra.Command {
	return &cobra.Command{
		Use:     "batch-upload <file1> [file2 ...]",
		Short:   "Upload multiple Linux artifacts concurrently",
		Args:    cobra.MinimumNArgs(1),
		Example: "  artifact-store batch-upload ./dist/*.deb",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()
			batch := state.svc.BatchUpload(ctx, args)

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "STATUS\tFILE\tKEY\tSIZE\tSHA256")

			for _, r := range batch.Results {
				if r.Err != nil {
					fmt.Fprintf(w, "FAIL\t%s\t-\t-\t%v\n", r.FilePath, r.Err)
				} else {
					fmt.Fprintf(w, "OK\t%s\t%s\t%s\t%s\n",
						r.FilePath, r.ObjectKey,
						humanize.Bytes(uint64(r.Size)), r.SHA256[:16]+"...")
				}
			}
			w.Flush()

			fmt.Fprintf(cmd.OutOrStdout(), "\nSummary: %d succeeded, %d failed (total: %d)\n",
				batch.Successful, batch.Failed, len(batch.Results))

			if batch.Failed > 0 {
				return fmt.Errorf("%d upload(s) failed", batch.Failed)
			}
			return nil
		},
	}
}

// ─── download ─────────────────────────────────────────────────────────────────

func newDownloadCommand(state *rootState) *cobra.Command {
	var destPath string

	cmd := &cobra.Command{
		Use:     "download <object-key>",
		Short:   "Download an artifact from storage",
		Args:    cobra.ExactArgs(1),
		Example: "  artifact-store download artifacts/2024/01/15/<uuid>/app.deb -d ./downloads",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()
			if destPath == "" {
				destPath = "."
			}
			if err := state.svc.Download(ctx, args[0], destPath); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "✓ Downloaded to %s\n", destPath)
			return nil
		},
	}

	cmd.Flags().StringVarP(&destPath, "dest", "d", ".", "destination directory or file path")
	return cmd
}

// ─── list ─────────────────────────────────────────────────────────────────────

func newListCommand(state *rootState) *cobra.Command {
	var (
		prefix    string
		maxKeys   int
		recursive bool
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List stored artifacts",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()
			summaries, err := state.svc.List(ctx, domain.ListOptions{
				Prefix:    prefix,
				MaxKeys:   maxKeys,
				Recursive: recursive,
			})
			if err != nil {
				return err
			}

			if len(summaries) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No artifacts found.")
				return nil
			}

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "KEY\tSIZE\tLAST MODIFIED\tETAG")
			for _, s := range summaries {
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
					s.Key,
					humanize.Bytes(uint64(s.Size)),
					s.LastModified.Format(time.RFC3339),
					s.ETag,
				)
			}
			w.Flush()
			fmt.Fprintf(cmd.OutOrStdout(), "\nTotal: %d artifact(s)\n", len(summaries))
			return nil
		},
	}

	cmd.Flags().StringVarP(&prefix, "prefix", "p", "artifacts/", "filter by key prefix")
	cmd.Flags().IntVarP(&maxKeys, "max", "m", 0, "maximum number of results (0 = unlimited)")
	cmd.Flags().BoolVarP(&recursive, "recursive", "r", true, "list all objects recursively")
	return cmd
}

// ─── inspect ──────────────────────────────────────────────────────────────────

func newInspectCommand(state *rootState) *cobra.Command {
	return &cobra.Command{
		Use:     "inspect <object-key>",
		Short:   "Inspect the metadata of a stored artifact",
		Args:    cobra.ExactArgs(1),
		Example: "  artifact-store inspect artifacts/2024/01/15/<uuid>/app.deb",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()
			meta, size, err := state.svc.Inspect(ctx, args[0])
			if err != nil {
				return err
			}

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "FIELD\tVALUE")
			fmt.Fprintf(w, "Key\t%s\n", args[0])
			fmt.Fprintf(w, "Size\t%s (%s bytes)\n", humanize.Bytes(uint64(size)), strconv.FormatInt(size, 10))
			fmt.Fprintf(w, "Original Name\t%s\n", meta.OriginalName)
			fmt.Fprintf(w, "Artifact Type\t%s\n", meta.ArtifactType)
			fmt.Fprintf(w, "SHA-256\t%s\n", meta.SHA256)
			fmt.Fprintf(w, "Upload Timestamp\t%s\n", meta.UploadTimestamp)
			fmt.Fprintf(w, "OS\t%s\n", meta.OS)
			fmt.Fprintf(w, "Architecture\t%s\n", meta.Architecture)
			fmt.Fprintf(w, "Hostname\t%s\n", meta.Hostname)
			fmt.Fprintf(w, "Username\t%s\n", meta.Username)
			w.Flush()
			return nil
		},
	}
}

// ─── delete ───────────────────────────────────────────────────────────────────

func newDeleteCommand(state *rootState) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:     "delete <object-key>",
		Short:   "Delete a stored artifact",
		Args:    cobra.ExactArgs(1),
		Example: "  artifact-store delete artifacts/2024/01/15/<uuid>/app.deb",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !force {
				fmt.Fprintf(cmd.OutOrStdout(), "Delete %q? [y/N]: ", args[0])
				var answer string
				fmt.Fscan(os.Stdin, &answer)
				if answer != "y" && answer != "Y" {
					fmt.Fprintln(cmd.OutOrStdout(), "Aborted.")
					return nil
				}
			}

			ctx := context.Background()
			if err := state.svc.Delete(ctx, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "✓ Deleted %s\n", args[0])
			return nil
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "skip confirmation prompt")
	return cmd
}

// ─── presign ──────────────────────────────────────────────────────────────────

func newPresignCommand(state *rootState) *cobra.Command {
	var expiry int

	cmd := &cobra.Command{
		Use:     "presign <object-key>",
		Short:   "Generate a presigned download URL for an artifact",
		Args:    cobra.ExactArgs(1),
		Example: "  artifact-store presign artifacts/2024/01/15/<uuid>/app.deb --expiry 3600",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()
			u, err := state.svc.GeneratePresignedURL(ctx, args[0], expiry)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), u)
			return nil
		},
	}

	cmd.Flags().IntVar(&expiry, "expiry", 3600, "URL expiry duration in seconds")
	return cmd
}

// ─── helpers ──────────────────────────────────────────────────────────────────

func printUploadResult(cmd *cobra.Command, r *domain.UploadResult) {
	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "FIELD\tVALUE")
	fmt.Fprintf(w, "Source\t%s\n", r.FilePath)
	fmt.Fprintf(w, "Object Key\t%s\n", r.ObjectKey)
	fmt.Fprintf(w, "Size\t%s\n", humanize.Bytes(uint64(r.Size)))
	fmt.Fprintf(w, "SHA-256\t%s\n", r.SHA256)
	w.Flush()
	fmt.Fprintln(cmd.OutOrStdout(), "\n✓ Upload successful")
}

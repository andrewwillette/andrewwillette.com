package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/andrewwillette/andrewwillettedotcom/dropbox"
	"github.com/spf13/cobra"
)

var errNoDropbox = errors.New("Dropbox not configured (DROPBOX_REFRESH_TOKEN unset); run dropbox-auth")

var listDropboxCmd = &cobra.Command{
	Use:     "list-dropbox",
	Short:   "List every file in the Dropbox app folder as id<TAB>path lines",
	Args:    cobra.NoArgs,
	PreRunE: requireConfig,
	RunE: func(cmd *cobra.Command, args []string) error {
		dbx := dropbox.NewClientFromConfig()
		if dbx == nil {
			return errNoDropbox
		}
		files, err := dbx.ListFolderRecursive(cmd.Context(), "")
		if err != nil {
			return err
		}
		var entries []entry
		for _, f := range files {
			entries = append(entries, entry{f.ID, f.PathDisplay})
		}
		return printEntries(cmd.OutOrStdout(), entries)
	},
}

var fetchDropboxOut string

var fetchDropboxCmd = &cobra.Command{
	Use:     "fetch-dropbox <id|path|shared-url>",
	Short:   "Write a Dropbox file to stdout or a file",
	Args:    cobra.ExactArgs(1),
	PreRunE: requireConfig,
	RunE: func(cmd *cobra.Command, args []string) error {
		dbx := dropbox.NewClientFromConfig()
		if dbx == nil {
			return errNoDropbox
		}
		target := keyOf(args[0])
		if strings.Contains(target, "dropbox.com/") {
			id, err := dbx.ResolveSharedLinkFileID(cmd.Context(), target)
			if err != nil {
				return fmt.Errorf("resolving shared link: %w", err)
			}
			target = id
		}
		content, err := dbx.Download(cmd.Context(), target)
		if err != nil {
			return err
		}
		if fetchDropboxOut != "" {
			return os.WriteFile(fetchDropboxOut, content, 0o644)
		}
		_, err = cmd.OutOrStdout().Write(content)
		return err
	},
}

func init() {
	fetchDropboxCmd.Flags().StringVarP(&fetchDropboxOut, "out", "o", "", "File to write (default stdout)")
	rootCmd.AddCommand(listDropboxCmd, fetchDropboxCmd)
}

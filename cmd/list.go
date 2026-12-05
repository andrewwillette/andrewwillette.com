package cmd

import (
	"github.com/andrewwillette/andrewwillettedotcom/aws"
	"github.com/spf13/cobra"
)

func audioEntries() ([]entry, error) {
	keys, err := aws.GetAudioKeysFromS3()
	var out []entry
	for _, k := range keys {
		out = append(out, entry{k, aws.FormatAudioTitle(k)})
	}
	return out, err
}

func sheetMusicEntries() ([]entry, error) {
	objs, err := aws.ListSheetMusicObjects()
	var out []entry
	for _, o := range objs {
		out = append(out, entry{o.Key, o.DisplayName})
	}
	return out, err
}

func showEntries() ([]entry, error) {
	shows, err := aws.ListShowObjects()
	var out []entry
	for _, s := range shows {
		out = append(out, entry{s.Key, s.Date + " " + s.Title})
	}
	return out, err
}

// collection is a kind of S3 content that can be listed and deleted by key.
type collection struct {
	name    string // as it appears in list-NAME
	single  string // as it appears in delete-NAME
	entries func() ([]entry, error)
	remove  func(key string) error
}

var collections = []collection{
	{"audio", "audio", audioEntries, deleteAudio},
	{"sheet-music", "sheet-music", sheetMusicEntries, aws.DeleteSheetMusicFromS3},
	{"shows", "show", showEntries, aws.DeleteShowFromS3},
}

func init() {
	for _, c := range collections {
		rootCmd.AddCommand(newListCmd(c), newDeleteCmd(c))
	}
}

func newListCmd(c collection) *cobra.Command {
	return &cobra.Command{
		Use:     "list-" + c.name,
		Short:   "List " + c.name + " in S3 as key<TAB>name lines",
		Args:    cobra.NoArgs,
		PreRunE: requireConfig,
		RunE: func(cmd *cobra.Command, args []string) error {
			entries, err := c.entries()
			if err != nil {
				return err
			}
			return printEntries(cmd.OutOrStdout(), entries)
		},
	}
}

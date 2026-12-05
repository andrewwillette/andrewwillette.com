package cmd

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/andrewwillette/andrewwillettedotcom/aws"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

func newDeleteCmd(c collection) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete-" + c.single + " [key...]",
		Short: "Delete " + c.name + " from S3 by key (fzf picker if no key is given)",
		Long: "Deletes each key and prints it. Keys, or whole lines, come from list-" + c.name + `.
All keys are checked before anything is deleted.`,
		PreRunE: requireConfig,
		RunE: func(cmd *cobra.Command, args []string) error {
			entries, err := c.entries()
			if err != nil {
				return err
			}
			targets, err := resolveKeys(args, entries)
			if err != nil {
				return err
			}
			for _, t := range targets {
				if err := confirm(fmt.Sprintf("Delete %s (%s)?", t.key, t.name), yes); err != nil {
					return err
				}
				if err := c.remove(t.key); err != nil {
					return err
				}
				fmt.Fprintln(cmd.OutOrStdout(), t.key)
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Don't ask for confirmation")
	return cmd
}

// deleteAudio deletes an audio object and its cover art.
func deleteAudio(key string) error {
	if err := aws.DeleteAudioFromS3(key); err != nil {
		return err
	}
	imageKey := strings.TrimSuffix(key, filepath.Ext(key)) + ".png"
	if err := aws.DeleteAudioFromS3(imageKey); err != nil {
		log.Warn().Err(err).Msgf("could not delete cover art %s", imageKey)
	}
	return nil
}

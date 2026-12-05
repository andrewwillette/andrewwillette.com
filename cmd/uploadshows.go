package cmd

import (
	"fmt"
	"time"

	"github.com/andrewwillette/andrewwillettedotcom/aws"
	"github.com/spf13/cobra"
)

var (
	showTitleFlag       string
	showDateFlag        string
	showTimeFlag        string
	showDescriptionFlag string
)

var uploadShowCmd = &cobra.Command{
	Use:     "upload-show",
	Short:   "Upload a show (title + description) to S3",
	PreRunE: requireConfig,
	RunE:    func(cmd *cobra.Command, args []string) error { return runUploadShow(cmd) },
}

func init() {
	uploadShowCmd.Flags().StringVarP(&showTitleFlag, "title", "t", "", "Show title")
	uploadShowCmd.Flags().StringVarP(&showDateFlag, "date", "D", "", "Show date (YYYY-MM-DD)")
	uploadShowCmd.Flags().StringVarP(&showTimeFlag, "time", "T", "", "Show time (e.g. 8:00pm-10:00pm)")
	uploadShowCmd.Flags().StringVarP(&showDescriptionFlag, "description", "d", "", "Show description")
	rootCmd.AddCommand(uploadShowCmd)
}

func runUploadShow(cmd *cobra.Command) error {
	fields := []struct {
		flag, label string
		value       *string
		required    bool
	}{
		{"title", "Show title: ", &showTitleFlag, true},
		{"date", "Show date (YYYY-MM-DD): ", &showDateFlag, true},
		{"time", "Show time (e.g. 8:00pm-10:00pm): ", &showTimeFlag, false},
		{"description", "Show description: ", &showDescriptionFlag, false},
	}
	for _, f := range fields {
		v, err := promptMissing(*f.value, cmd.Flags().Changed(f.flag), f.label)
		if err != nil {
			return err
		}
		if v == "" && f.required {
			return fmt.Errorf("--%s is required", f.flag)
		}
		*f.value = v
	}
	if _, err := time.Parse(time.DateOnly, showDateFlag); err != nil {
		return fmt.Errorf("--date must be YYYY-MM-DD, got %q", showDateFlag)
	}
	return aws.PutShowJSON(showTitleFlag, showDateFlag, showTimeFlag, showDescriptionFlag)
}

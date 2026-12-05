package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/andrewwillette/andrewwillettedotcom/config"
	"github.com/andrewwillette/andrewwillettedotcom/log"
	"github.com/spf13/cobra"
)

var verboseFlag bool

var rootCmd = &cobra.Command{
	Use:           "andrewwillettedotcom",
	Short:         "CLI for andrewwillette.com",
	Long:          `CLI for managing andrewwillette.com server and uploading media`,
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		log.ConfigureCLI(verboseFlag)
	},
}

func init() {
	rootCmd.PersistentFlags().BoolVarP(&verboseFlag, "verbose", "v", false, "Log what is happening to stderr")
}

// requireConfig is the PreRunE of every command that needs the config file.
func requireConfig(cmd *cobra.Command, args []string) error {
	if err := config.Load(); err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	return nil
}

// Execute runs the CLI. Data goes to stdout and diagnostics to stderr. Exit
// status is 0 on success, 130 if the user cancelled a picker, else 1.
func Execute() {
	err := rootCmd.Execute()
	switch {
	case err == nil:
	case errors.Is(err, errCancelled):
		os.Exit(130)
	default:
		fmt.Fprintln(os.Stderr, "andrewwillettedotcom:", err)
		os.Exit(1)
	}
}

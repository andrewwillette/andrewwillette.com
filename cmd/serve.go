package cmd

import (
	"os"

	applog "github.com/andrewwillette/andrewwillettedotcom/log"
	"github.com/andrewwillette/andrewwillettedotcom/server"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var serveCmd = &cobra.Command{
	Use:     "serve",
	Short:   "Start the web server",
	Args:    cobra.NoArgs,
	PreRunE: requireConfig,
	Run: func(cmd *cobra.Command, args []string) {
		applog.Configure()
		log.Info().Msg("starting andrewwillette.com server")
		server.StartServer(os.Getenv("ENV") == "PROD")
	},
}

func init() {
	rootCmd.AddCommand(serveCmd)
}

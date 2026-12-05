package cmd

import (
	"fmt"
	"io"
	"os"

	"github.com/andrewwillette/andrewwillettedotcom/server/chordcharts"
	"github.com/spf13/cobra"
)

var (
	formatChordChartsDirFlag string
	formatChordChartsCheck   bool
	formatChordChartsStdin   bool
)

var formatChordChartsCmd = &cobra.Command{
	Use:   "format-chord-charts",
	Short: "Line up the bars in local .chord files",
	Long: `Rewrites each .chord file so the bars on its chord lines line up in
columns, with one space between each bar and the chord after it. Headers,
section labels, and blank lines are left alone.

With --check, nothing is written. The command lists the files that need
formatting and exits with status 1 if there are any.

With --stdin, a single chart is read from stdin and the formatted chart is
written to stdout. No files are touched; this is meant for editor
format-on-save.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if formatChordChartsStdin {
			return runFormatChordChartStdin()
		}
		dir, err := resolveChordChartsDir(formatChordChartsDirFlag)
		if err != nil {
			return err
		}
		return runFormatChordCharts(dir)
	},
}

func init() {
	formatChordChartsCmd.Flags().StringVar(&formatChordChartsDirFlag, "dir", "", "Local directory of .chord files (default: CHORD_CHARTS_DIR config, else "+defaultChordChartsDir+")")
	formatChordChartsCmd.Flags().BoolVar(&formatChordChartsCheck, "check", false, "List files that need formatting without changing them; exit 1 if any do")
	formatChordChartsCmd.Flags().BoolVar(&formatChordChartsStdin, "stdin", false, "Format one chart read from stdin and write it to stdout")
	rootCmd.AddCommand(formatChordChartsCmd)
}

func runFormatChordChartStdin() error {
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("reading stdin: %w", err)
	}
	_, err = io.WriteString(os.Stdout, chordcharts.FormatFile(string(raw)))
	return err
}

func runFormatChordCharts(dir string) error {
	files, err := readChordFiles(dir)
	if err != nil {
		return err
	}
	var changed int
	for _, f := range files {
		formatted := chordcharts.FormatFile(f.raw)
		if formatted == f.raw {
			continue
		}
		changed++
		if !formatChordChartsCheck {
			if err := os.WriteFile(f.path, []byte(formatted), 0o644); err != nil {
				return err
			}
		}
		fmt.Println(f.path)
	}
	if formatChordChartsCheck && changed > 0 {
		return fmt.Errorf("%d chord file(s) need formatting", changed)
	}
	return nil
}

package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/andrewwillette/andrewwillettedotcom/aws"
	"github.com/andrewwillette/andrewwillettedotcom/config"
	"github.com/andrewwillette/andrewwillettedotcom/server/chordcharts"
	"github.com/spf13/cobra"
)

const defaultChordChartsDir = "server/chordcharts/charts"

var (
	syncChordChartsDir    string
	syncChordChartsDryRun bool
	syncChordChartsYes    bool
)

var syncChordChartsCmd = &cobra.Command{
	Use:   "sync-chord-charts",
	Short: "Make the chord charts in S3 match the local .chord files",
	Long: `Validates the local .chord files and makes S3 match them, deleting charts that
no longer exist locally (or are now drafts). Local files are never changed; if
any need formatting, run format-chord-charts first. Deletions are confirmed.

Prints one action<TAB>chart line per change. With --dry-run that is all it does.`,
	Args:    cobra.NoArgs,
	PreRunE: requireConfig,
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := resolveChordChartsDir(syncChordChartsDir)
		if err != nil {
			return err
		}
		return runSyncChordCharts(dir)
	},
}

func init() {
	f := syncChordChartsCmd.Flags()
	f.StringVar(&syncChordChartsDir, "dir", "", "Local directory of .chord files (default: CHORD_CHARTS_DIR config, else "+defaultChordChartsDir+")")
	f.BoolVarP(&syncChordChartsDryRun, "dry-run", "n", false, "Print what would change without changing it")
	f.BoolVarP(&syncChordChartsYes, "yes", "y", false, "Delete charts without asking")
	rootCmd.AddCommand(syncChordChartsCmd)
}

// resolveChordChartsDir picks dir, then the CHORD_CHARTS_DIR config value,
// then the repo-relative default, expanding a leading "~/". Config is only
// consulted when dir is empty, and is optional.
func resolveChordChartsDir(dir string) (string, error) {
	if dir == "" {
		if err := config.Load(); err == nil {
			dir = config.C.ChordChartsDir
		}
	}
	if dir == "" {
		dir = defaultChordChartsDir
	}
	if strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("expanding %q: %w", dir, err)
		}
		dir = filepath.Join(home, dir[2:])
	}
	return dir, nil
}

type chordFile struct{ name, path, raw string }

func readChordFiles(dir string) ([]chordFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("%w (set --dir or CHORD_CHARTS_DIR)", err)
	}
	var files []chordFile
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".chord") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		files = append(files, chordFile{e.Name(), path, string(raw)})
	}
	return files, nil
}

// loadChordCharts returns the publishable charts, or every problem found.
func loadChordCharts(files []chordFile) (items []aws.ChordChartJSONObject, problems []string) {
	for _, f := range files {
		parsed, err := chordcharts.ParseChordFile(f.name, f.raw)
		// A draft is skipped even if the rest of its header is broken, as long
		// as the Draft line comes before the problem.
		if parsed.Draft {
			continue
		}
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %s", f.path, err))
			continue
		}
		for _, ve := range chordcharts.Validate(parsed) {
			problems = append(problems, fmt.Sprintf("%s: %s", f.path, ve))
		}
		if chordcharts.FormatFile(f.raw) != f.raw {
			problems = append(problems, f.path+": needs formatting (run format-chord-charts)")
		}
		items = append(items, aws.ChordChartJSONObject{
			Title:         parsed.Title,
			Artist:        parsed.Artist,
			DefaultKey:    parsed.DefaultKey,
			TimeSignature: parsed.TimeSignature,
			Notes:         parsed.Notes,
			URLVal:        parsed.URLVal(),
			FileName:      parsed.FileName,
			Body:          parsed.Body,
		})
	}
	return items, problems
}

func runSyncChordCharts(dir string) error {
	files, err := readChordFiles(dir)
	if err != nil {
		return err
	}
	items, problems := loadChordCharts(files)
	if len(problems) > 0 {
		return fmt.Errorf("nothing was synced:\n  %s", strings.Join(problems, "\n  "))
	}
	if len(items) == 0 {
		return fmt.Errorf("no non-draft .chord files found in %q", dir)
	}
	plan, err := aws.PlanChordChartSync(items)
	if err != nil {
		return err
	}
	if !syncChordChartsDryRun {
		if len(plan.Deleted) > 0 {
			q := fmt.Sprintf("Delete %d chart(s) from S3: %s?", len(plan.Deleted), strings.Join(plan.Deleted, ", "))
			if err := confirm(q, syncChordChartsYes); err != nil {
				return err
			}
		}
		if err := aws.ApplyChordChartPlan(plan); err != nil {
			return err
		}
	}
	for _, group := range []struct {
		action string
		charts []string
	}{{"add", plan.Added}, {"update", plan.Updated}, {"delete", plan.Deleted}} {
		for _, c := range group.charts {
			fmt.Printf("%s\t%s\n", group.action, c)
		}
	}
	return nil
}

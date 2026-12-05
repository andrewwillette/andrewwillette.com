package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/andrewwillette/andrewwillettedotcom/aws"
	"github.com/andrewwillette/andrewwillettedotcom/images"

	"github.com/spf13/cobra"
)

var (
	audioFilePath  string
	audioFileDir   string
	audioResultDir string
	audioYes       bool
)

var uploadAudioCmd = &cobra.Command{
	Use:   "upload-audio [file...]",
	Short: "Upload audio files, with generated cover art, to S3",
	Long: `Uploads each file and prints its S3 key. All files are checked before
anything is uploaded. An existing object is replaced by the upload itself, so a
failed upload leaves it in place.`,
	PreRunE: requireConfig,
	RunE: func(cmd *cobra.Command, args []string) error {
		files := args
		if audioFilePath != "" {
			files = append(files, audioFilePath)
		}
		if audioFileDir != "" {
			picked, err := pickAudioFile(audioFileDir)
			if err != nil {
				return err
			}
			files = append(files, picked)
		}
		if len(files) == 0 {
			return fmt.Errorf("no audio file given (pass files, or --dir to pick one)")
		}
		return uploadAudioFiles(files)
	},
}

func init() {
	f := uploadAudioCmd.Flags()
	f.StringVarP(&audioFilePath, "file", "f", "", "Path to audio file (same as an argument)")
	f.StringVarP(&audioFileDir, "dir", "d", "", "Pick an audio file from this directory with fzf")
	f.StringVarP(&audioResultDir, "result-dir", "r", "", "Directory to move the uploaded file into (with timestamp suffix)")
	f.BoolVarP(&audioYes, "yes", "y", false, "Replace existing audio without asking")
	rootCmd.AddCommand(uploadAudioCmd)
}

func pickAudioFile(dir string) (string, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var names []string
	for _, f := range files {
		if checkAudioFile(filepath.Join(dir, f.Name())) == nil {
			names = append(names, f.Name())
		}
	}
	if len(names) == 0 {
		return "", fmt.Errorf("no .wav or .mp3 files in %s", dir)
	}
	picked, err := pickLine(names)
	return filepath.Join(dir, picked), err
}

// uploadAudioFiles does every check and all local work it can before it
// changes anything in S3.
func uploadAudioFiles(files []string) error {
	if err := checkUploadInputs(files, audioResultDir); err != nil {
		return err
	}
	existing, err := aws.GetAudioKeysFromS3()
	if err != nil {
		return err
	}
	exists := make(map[string]bool, len(existing))
	for _, k := range existing {
		exists[k] = true
	}
	for _, f := range files {
		if key := aws.AudioKey(f); exists[key] {
			if err := confirm(fmt.Sprintf("Replace %s?", key), audioYes); err != nil {
				return err
			}
		}
	}

	artDir, err := os.MkdirTemp("", "coverart")
	if err != nil {
		return err
	}
	defer os.RemoveAll(artDir)

	for _, f := range files {
		art, err := images.GenerateSingleCoverArt(f, artDir)
		if err != nil {
			return fmt.Errorf("generating cover art for %s: %w", f, err)
		}
		if err := aws.UploadAudioToS3(f); err != nil {
			return err
		}
		if err := aws.UploadAudioImageToS3(art); err != nil {
			return fmt.Errorf("audio uploaded, but not its cover art: %w", err)
		}
		fmt.Println(aws.AudioKey(f))
		if audioResultDir != "" {
			if err := moveToResultDir(f, audioResultDir); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkUploadInputs(files []string, resultDir string) error {
	seen := map[string]string{}
	for _, f := range files {
		if err := checkAudioFile(f); err != nil {
			return err
		}
		base := filepath.Base(f)
		if other, dup := seen[base]; dup {
			return fmt.Errorf("%s and %s would have the same S3 key", other, f)
		}
		seen[base] = f
	}
	if resultDir == "" {
		return nil
	}
	info, err := os.Stat(resultDir)
	if err != nil {
		return fmt.Errorf("result-dir: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("result-dir %s is not a directory", resultDir)
	}
	return nil
}

func checkAudioFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(path))
	if !info.Mode().IsRegular() || (ext != ".wav" && ext != ".mp3") {
		return fmt.Errorf("%s: not a .wav or .mp3 file", path)
	}
	return nil
}

// moveToResultDir moves src into destDir, inserting a timestamp before the extension.
// e.g. song.mp3 → destDir/song_20260625_153045.mp3
func moveToResultDir(src, destDir string) error {
	ext := filepath.Ext(src)
	base := strings.TrimSuffix(filepath.Base(src), ext)
	ts := time.Now().Format("20060102_150405")
	return os.Rename(src, filepath.Join(destDir, fmt.Sprintf("%s_%s%s", base, ts, ext)))
}

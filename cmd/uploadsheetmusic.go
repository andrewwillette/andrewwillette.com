package cmd

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"strings"

	"github.com/andrewwillette/andrewwillettedotcom/aws"
	webCfg "github.com/andrewwillette/andrewwillettedotcom/config"
	"github.com/andrewwillette/andrewwillettedotcom/dropbox"
	"github.com/andrewwillette/andrewwillettedotcom/internal/stringutil"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	sheetNameFlag     string
	sheetURLFlag      string
	sheetOverwriteFlg bool
)

var uploadSheetMusicCmd = &cobra.Command{
	Use:     "upload-sheet-music",
	Short:   "Upload a Dropbox sheet-music link (JSON) to S3",
	PreRunE: requireConfig,
	RunE:    func(cmd *cobra.Command, args []string) error { return runUploadSheetMusic() },
}

func init() {
	uploadSheetMusicCmd.Flags().StringVarP(&sheetNameFlag, "name", "n", "", "Display name (e.g., \"Jerusalem Ridge\")")
	uploadSheetMusicCmd.Flags().StringVarP(&sheetURLFlag, "url", "u", "", "Dropbox URL to the PDF (skips the interactive Dropbox folder/fzf select)")
	uploadSheetMusicCmd.Flags().BoolVarP(&sheetOverwriteFlg, "overwrite", "y", false, "Overwrite an existing entry without asking")
	uploadSheetMusicCmd.Flags().BoolVar(&sheetOverwriteFlg, "yes", false, "Same as --overwrite")
	rootCmd.AddCommand(uploadSheetMusicCmd)
}

func runUploadSheetMusic() error {
	ctx := context.Background()

	dropboxURL := strings.TrimSpace(sheetURLFlag)
	var fileID string
	var defaultName string

	if dropboxURL != "" {
		if err := validateDropboxURL(dropboxURL); err != nil {
			return fmt.Errorf("invalid dropbox url: %w", err)
		}
		defaultName = defaultNameFromURL(dropboxURL)
		fileID = resolveDropboxFileID(ctx, dropboxURL)
	} else {
		dbx := dropbox.NewClientFromConfig()
		if dbx == nil {
			return fmt.Errorf("Dropbox API not configured (DROPBOX_REFRESH_TOKEN unset); run `dropbox-auth` first, or pass --url to enter a link manually")
		}

		file, err := selectDropboxFile(ctx, dbx)
		if err != nil {
			return err
		}
		fileID = file.ID
		defaultName = defaultNameFromFilename(file.Name)

		sharedURL, err := dbx.GetOrCreateSharedLink(ctx, file.ID)
		if err != nil {
			return fmt.Errorf("failed to get shared link for %q: %w", file.Name, err)
		}
		dropboxURL = sharedURL
	}

	displayName := strings.TrimSpace(sheetNameFlag)
	if displayName == "" {
		if !interactive() {
			return fmt.Errorf("--name is required (stdin is not a terminal)")
		}
		var err error
		displayName, err = prompt(fmt.Sprintf("Display name [%s]: ", defaultName))
		if err != nil {
			return err
		}
		if displayName == "" {
			displayName = defaultName
		}
	}

	slug := stringutil.Slugify(displayName)
	key := stringutil.EnsureTrailingSlash(webCfg.C.SheetMusicS3BucketPrefix) + slug + ".json"

	exists, err := keyExistsInS3(key)
	if err != nil {
		return err
	}
	if exists {
		if err := confirm(fmt.Sprintf("Overwrite %s?", key), sheetOverwriteFlg); err != nil {
			return err
		}
	}

	if err := aws.PutSheetJSON(displayName, dropboxURL, fileID); err != nil {
		return err
	}
	fmt.Println(key)
	return nil
}

// selectDropboxFile lists the configured Dropbox folder and lets the user
// pick a file via fzf.
func selectDropboxFile(ctx context.Context, dbx *dropbox.Client) (dropbox.FileMetadata, error) {
	files, err := dbx.ListFolder(ctx, webCfg.C.DropboxSheetMusicFolder)
	if err != nil {
		return dropbox.FileMetadata{}, fmt.Errorf("failed to list dropbox folder %q: %w", webCfg.C.DropboxSheetMusicFolder, err)
	}
	if len(files) == 0 {
		return dropbox.FileMetadata{}, fmt.Errorf("no files found in dropbox folder %q", webCfg.C.DropboxSheetMusicFolder)
	}

	lines := make([]string, len(files))
	for i, f := range files {
		lines[i] = entry{f.ID, f.Name}.line()
	}
	picked, err := pickLine(lines)
	if err != nil {
		return dropbox.FileMetadata{}, err
	}
	for _, f := range files {
		if f.ID == keyOf(picked) {
			return f, nil
		}
	}
	return dropbox.FileMetadata{}, fmt.Errorf("selected file %q not found in listing", picked)
}

// defaultNameFromFilename derives a display name suggestion from a Dropbox filename.
func defaultNameFromFilename(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	base = strings.ReplaceAll(base, "_", " ")
	base = strings.ReplaceAll(base, "-", " ")
	base = strings.TrimSpace(base)
	if base == "" {
		return "Untitled"
	}
	return toTitleWords(base)
}

// resolveDropboxFileID looks up the stable Dropbox file ID backing a shared
// URL, so the link refresh job can find this file later even if it's renamed
// or moved. Returns "" (logging a warning) if Dropbox isn't configured yet or
// the lookup fails — the entry is still saved, just without that safety net.
func resolveDropboxFileID(ctx context.Context, dropboxURL string) string {
	dbx := dropbox.NewClientFromConfig()
	if dbx == nil {
		log.Warn().Msg("Dropbox API not configured (DROPBOX_REFRESH_TOKEN unset); saving entry without a file ID, so it won't be covered by the automatic link refresh job")
		return ""
	}
	fileID, err := dbx.ResolveSharedLinkFileID(ctx, dropboxURL)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to resolve Dropbox file ID for this URL; saving entry without one")
		return ""
	}
	return fileID
}

func validateDropboxURL(u string) error {
	log.Debug().Msgf("Validating dropbox URL: %s", u)
	parsed, err := url.Parse(u)
	if err != nil {
		return err
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return fmt.Errorf("url scheme must be http/https, scheme identified as %v", parsed.Scheme)
	}
	host := strings.ToLower(parsed.Host)
	if !strings.Contains(host, "dropbox.com") {
		log.Warn().Msg("URL host is not dropbox.com; continuing anyway")
	}
	if strings.TrimSpace(parsed.Path) == "" || parsed.Path == "/" {
		return fmt.Errorf("url path looks empty")
	}
	return nil
}

func defaultNameFromURL(u string) string {
	parsed, err := url.Parse(u)
	if err != nil {
		return "Untitled"
	}
	base := path.Base(parsed.Path)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	base = strings.ReplaceAll(base, "_", " ")
	base = strings.ReplaceAll(base, "-", " ")
	base = strings.ReplaceAll(base, "%20", " ")
	base = strings.TrimSpace(base)
	if base == "" {
		return "Untitled"
	}
	return toTitleWords(base)
}

func toTitleWords(s string) string {
	parts := strings.Fields(s)
	for i := range parts {
		if len(parts[i]) == 0 {
			continue
		}
		runes := []rune(parts[i])
		runes[0] = []rune(strings.ToUpper(string(runes[0])))[0]
		parts[i] = string(runes)
	}
	return strings.Join(parts, " ")
}

func keyExistsInS3(fullKey string) (bool, error) {
	objs, err := aws.ListSheetMusicObjects()
	if err != nil {
		return false, err
	}
	for _, o := range objs {
		if o.Key == fullKey {
			return true, nil
		}
	}
	return false, nil
}

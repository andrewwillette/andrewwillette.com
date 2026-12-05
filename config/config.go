package config

import (
	"os"

	"github.com/rs/zerolog/log"
	"github.com/spf13/viper"
)

var C Config

const defaultConfigDir = "/.config/andrewwillette.com"

// Load reads the config into C. Commands that need no config never call it.
func Load() error {
	res, err := LoadDefaultConfig(".")
	if err != nil {
		return err
	}
	C = res
	return nil
}

type Config struct {
	// BackgroundJobsEnabled runs the jobs that consume or write shared
	// production state: the SQS poller (which deletes the messages it reads),
	// the sheet music link refresh and the traffic backup. Defaults to true
	// only when ENV=PROD.
	BackgroundJobsEnabled bool `mapstructure:"BACKGROUND_JOBS_ENABLED"`
	// HTTPPort is the plain-HTTP port used when TLS is off.
	HTTPPort                  int    `mapstructure:"HTTP_PORT"`
	PProfEnabled              bool   `mapstructure:"PPROF_ENABLED"`
	LogLevel                  string `mapstructure:"LOG_LEVEL"`
	LogConsole                bool   `mapstructure:"LOG_CONSOLE"`
	LogFile                   bool   `mapstructure:"LOG_FILE"`
	LogJSON                   bool   `mapstructure:"LOG_JSON"`
	LogDir                    string `mapstructure:"LOG_DIR"`
	LogFileName               string `mapstructure:"LOG_FILE_NAME"`
	LogFileMaxMB              int    `mapstructure:"LOG_FILE_MAX_MB"`
	LogFileMaxBacks           int    `mapstructure:"LOG_FILE_MAX_BACKUPS"`
	LogFileMaxAge             int    `mapstructure:"LOG_FILE_MAX_AGE"`
	AudioS3BucketName         string `mapstructure:"AUDIO_S3_BUCKET_NAME"`
	AudioS3BucketPrefix       string `mapstructure:"AUDIO_S3_BUCKET_PREFIX"`
	AudioS3Region             string `mapstructure:"AUDIO_S3_REGION"`
	AudioS3URL                string `mapstructure:"AUDIO_S3_URL"`
	AudioSQSURL               string `mapstructure:"AUDIO_SQS_URL"`
	SheetMusicS3BucketName    string `mapstructure:"SHEET_S3_BUCKET_NAME"`
	SheetMusicS3BucketPrefix  string `mapstructure:"SHEET_S3_BUCKET_PREFIX"` // e.g. "dropbox_sheetmusic/"
	SheetMusicS3Region        string `mapstructure:"SHEET_S3_REGION"`
	ShowsS3BucketName         string `mapstructure:"SHOWS_S3_BUCKET_NAME"`
	ShowsS3BucketPrefix       string `mapstructure:"SHOWS_S3_BUCKET_PREFIX"` // e.g. "shows/"
	ShowsS3Region             string `mapstructure:"SHOWS_S3_REGION"`
	ChordChartsS3BucketName   string `mapstructure:"CHORD_CHARTS_S3_BUCKET_NAME"`
	ChordChartsS3BucketPrefix string `mapstructure:"CHORD_CHARTS_S3_BUCKET_PREFIX"` // e.g. "chord_charts/"
	ChordChartsS3Region       string `mapstructure:"CHORD_CHARTS_S3_REGION"`
	ChordChartsDir            string `mapstructure:"CHORD_CHARTS_DIR"` // local .chord files for sync-chord-charts; "~/" is expanded
	HomePageImageS3URL        string `mapstructure:"HOME_PAGE_IMAGE_S3_URL"`
	AdminPassword             string `mapstructure:"PERSONAL_WEBSITE_PASSWORD"`
	TrafficDBPath             string `mapstructure:"TRAFFIC_DB_PATH"`
	BackupS3BucketName        string `mapstructure:"BACKUP_S3_BUCKET_NAME"`   // where the server snapshots traffic.db; unset disables backups
	BackupS3BucketPrefix      string `mapstructure:"BACKUP_S3_BUCKET_PREFIX"` // e.g. "backups/"
	DropboxAppKey             string `mapstructure:"DROPBOX_APP_KEY"`
	DropboxAppSecret          string `mapstructure:"DROPBOX_APP_SECRET"`
	DropboxRefreshToken       string `mapstructure:"DROPBOX_REFRESH_TOKEN"`
	DropboxSheetMusicFolder   string `mapstructure:"DROPBOX_SHEET_MUSIC_FOLDER"` // relative to the app's Dropbox access root; "" means that root itself
	GitHost                   string `mapstructure:"GIT_HOST"`                   // e.g. "git.andrewwillette.com"; unset disables the git proxy
	GitUpstreamURL            string `mapstructure:"GIT_UPSTREAM_URL"`           // where Forgejo listens, e.g. "http://127.0.0.1:3000"
}

func LoadDefaultConfig(fallbackpath string) (config Config, err error) {
	envVal := os.Getenv("ENV")
	configName := "nonprod"
	if envVal == "PROD" {
		configName = "prod"
	}

	log.Debug().Msgf("config: ENV=%q, looking for %s.env", envVal, configName)

	viper.SetConfigName(configName)
	viper.SetConfigType("env")
	viper.AutomaticEnv()
	viper.SetDefault("BACKGROUND_JOBS_ENABLED", envVal == "PROD")
	viper.SetDefault("HTTP_PORT", 80)
	// Bound explicitly so it can come from the environment alone, without an
	// entry in the .env file.
	if err := viper.BindEnv("PERSONAL_WEBSITE_PASSWORD"); err != nil {
		return config, err
	}

	var readErr error
	home, herr := os.UserHomeDir()
	if herr == nil {
		configDir := home + defaultConfigDir
		log.Debug().Msgf("config: trying %s/%s.env", configDir, configName)
		viper.AddConfigPath(configDir)
		readErr = viper.ReadInConfig()
	}

	if readErr != nil || herr != nil {
		log.Debug().Msgf("config: trying fallback %s/%s.env", fallbackpath, configName)
		viper.AddConfigPath(fallbackpath)
		readErr = viper.ReadInConfig()
	}

	if readErr != nil {
		return config, readErr
	}

	log.Debug().Msgf("config: loaded from %s", viper.ConfigFileUsed())

	if err = viper.Unmarshal(&config); err != nil {
		return config, err
	}

	// Default traffic DB path
	if config.TrafficDBPath == "" {
		if envVal == "PROD" {
			config.TrafficDBPath = "/app/traffic.db"
		} else {
			config.TrafficDBPath = "./traffic.db"
		}
	}

	log.Debug().Msgf("config: AdminPassword set=%v", config.AdminPassword != "")

	return config, nil
}

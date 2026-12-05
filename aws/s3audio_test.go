package aws

import (
	"fmt"
	"os"
	"testing"

	webCfg "github.com/andrewwillette/andrewwillettedotcom/config"
)

// requireLive skips tests that touch the real S3 bucket.
func requireLive(t *testing.T) {
	t.Helper()
	if os.Getenv("LIVE_S3_TESTS") != "1" {
		t.Skip("set LIVE_S3_TESTS=1 to run against the real bucket")
	}
	if err := webCfg.Load(); err != nil {
		t.Fatal(err)
	}
}

func TestGetS3Songs(t *testing.T) {
	requireLive(t)
	songs, err := GetAudioFromS3()
	if err != nil {
		t.Errorf("listSongs() failed: %v", err)
	}
	fmt.Printf("%+v\n", songs)
}

func TestFormatAudioTitle(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"audio/this_is_a_test.mp3", "This Is A Test"},
	}
	fmt.Printf("testing %v\n", FormatAudioTitle("audio/this_is_a_test.mp3"))
	for _, test := range tests {
		if got := FormatAudioTitle(test.input); got != test.expected {
			t.Errorf("FormatAudioTitle(%q) = %q, want %q", test.input, got, test.expected)
		}
	}
}

func TestUploadAudioToS3(t *testing.T) {
	requireLive(t)
	userHome := os.Getenv("HOME")
	file := fmt.Sprintf("%s/recordings/wasted_words_kick.wav", userHome)
	UploadAudioToS3(file)
}

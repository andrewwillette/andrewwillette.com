package traffic

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestInsightHelpers(t *testing.T) {
	require.True(t, isLocalIP("::1"))
	require.True(t, isLocalIP("127.0.0.1"))
	require.True(t, isLocalIP("192.168.1.10"))
	require.False(t, isLocalIP("8.8.8.8"))

	require.Equal(t, "Automated", classifyUserAgent("curl/8.7.1"))
	require.Equal(t, "Automated", classifyUserAgent("git/2.50.1"))
	require.Equal(t, "Automated", classifyUserAgent("Mozilla/5.0 HeadlessChrome/156.0.0.0"))
	require.Equal(t, "Browser", classifyUserAgent("Mozilla/5.0 Chrome/155.0.0.0 Safari/537.36"))
	require.Equal(t, "Unknown", classifyUserAgent(""))
	require.Equal(t, "Other", classifyUserAgent("some-client/1.0"))

	require.Equal(t, "example.com", referrerSource("https://example.com/page"))
	require.Equal(t, "", referrerSource("https://andrewwillette.com/music"))
	require.Equal(t, "", referrerSource("http://localhost/"))
	require.Equal(t, "", referrerSource("not a url"))

	require.Equal(t, "Chrome 155 (macOS)", summarizeUserAgent("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/155.0.0.0 Safari/537.36"))
	require.Equal(t, "HeadlessChrome 156 (macOS)", summarizeUserAgent("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/156.0.0.0 Safari/537.36"))
	require.Equal(t, "Firefox 120 (Windows)", summarizeUserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) Firefox/120.0"))
	require.Equal(t, "curl/8.7.1", summarizeUserAgent("curl/8.7.1"))
	require.Equal(t, "(empty)", summarizeUserAgent(""))
}

func TestGetInsights(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "traffic.db")
	require.NoError(t, InitDB(tmp))
	t.Cleanup(func() {
		if db != nil {
			_ = db.Close()
			db = nil
		}
	})

	now := time.Now().UTC()
	rows := []struct {
		path, ip, ua, ref string
		ago               time.Duration
	}{
		{"/", "::1", "Mozilla/5.0 Chrome/155.0.0.0 Safari/537.36", "", time.Minute},
		{"/music", "::1", "Mozilla/5.0 Chrome/155.0.0.0 Safari/537.36", "http://localhost/", time.Hour},
		{"/", "8.8.8.8", "curl/8.7.1", "https://example.com/post", 30 * time.Minute},
		{"/blog", "8.8.8.8", "curl/8.7.1", "", 2 * time.Hour},
		{"/old", "203.0.113.5", "Mozilla/5.0 Firefox/120.0", "", 72 * time.Hour},
	}
	for _, r := range rows {
		ts := now.Add(-r.ago).Format(time.RFC3339Nano)
		_, err := db.Exec(
			"INSERT INTO requests (path, ip, user_agent, referrer, timestamp) VALUES (?, ?, ?, ?, ?)",
			r.path, r.ip, r.ua, r.ref, ts,
		)
		require.NoError(t, err)
	}
	_, err := db.Exec(
		"INSERT INTO suspicious_requests (path, ip, user_agent, timestamp) VALUES (?, ?, ?, ?)",
		"/wp-login.php", "203.0.113.5", "curl/8.7.1", now.Format(time.RFC3339Nano),
	)
	require.NoError(t, err)

	suspicious := GetSuspiciousSummary()
	failedAuths := GetFailedAuthSummary()
	insights := GetInsights(suspicious, failedAuths)

	require.NotEmpty(t, insights.Stats)
	require.Equal(t, "5", insights.Stats[0].Value)
	require.Equal(t, "3", insights.Stats[1].Value)
	require.Equal(t, "4", insights.Stats[2].Value) // last 24h: 4 requests
	require.Equal(t, "1", insights.Stats[5].Value) // suspicious probes

	joined := strings.Join(insights.Highlights, "\n")
	require.Contains(t, joined, "Most requested path: / (2 requests, 40% of traffic).")
	require.Contains(t, joined, "came from loopback or private IPs")
	require.Contains(t, joined, "automated clients")
	require.Contains(t, joined, "Top external referrer: example.com")
	require.Contains(t, joined, "top target /wp-login.php")

	require.Len(t, insights.TopPaths, 4)
	require.Equal(t, "/", insights.TopPaths[0].Path)
	var clientCategories []string
	for _, c := range insights.TopClients {
		clientCategories = append(clientCategories, c.Category)
	}
	require.Contains(t, clientCategories, "Automated")
	require.Contains(t, clientCategories, "Browser")
	require.Len(t, insights.Daily, 14)
	require.Equal(t, 4, insights.DailyMax)
	require.NotEmpty(t, insights.Daily[13].BarHeight)
	var clientLabels []string
	for _, c := range insights.TopClients {
		clientLabels = append(clientLabels, c.Display)
	}
	require.Contains(t, clientLabels, "curl/8.7.1")
	require.Contains(t, clientLabels, "Chrome 155")
	require.Contains(t, clientLabels, "Firefox 120")
	require.Len(t, insights.Referrers, 1)
	require.Equal(t, "example.com", insights.Referrers[0].Source)
}

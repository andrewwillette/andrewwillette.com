package traffic

import (
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
)

type InsightStat struct {
	Label string
	Value string
	Hint  string
}

type DailyTraffic struct {
	Date      string
	Label     string
	Count     int
	BarHeight int
	ShowLabel bool
	IsToday   bool
}

type PathStat struct {
	Path    string
	Count   int
	Percent int
}

type ClientStat struct {
	UserAgent string
	Display   string
	Category  string
	Count     int
	Percent   int
}

type IPStat struct {
	IP      string
	Count   int
	Percent int
	Last    time.Time
	Local   bool
}

type ReferrerStat struct {
	Source  string
	Count   int
	Percent int
}

type AdminInsights struct {
	Stats      []InsightStat
	Highlights []string
	Daily      []DailyTraffic
	DailyMax   int
	TopPaths   []PathStat
	TopClients []ClientStat
	TopIPs     []IPStat
	Referrers  []ReferrerStat
}

func isLocalIP(ipStr string) bool {
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()
}

func classifyUserAgent(ua string) string {
	lower := strings.ToLower(strings.TrimSpace(ua))
	if lower == "" {
		return "Unknown"
	}
	automatedMarkers := []string{
		"bot", "crawler", "spider", "slurp", "curl", "wget", "httpie",
		"python", "go-http-client", "git/", "headlesschrome", "phantomjs",
		"puppeteer", "playwright", "postman", "insomnia", "axios", "okhttp",
		"java/", "libwww", "scrapy", "facebookexternalhit", "monitor",
	}
	for _, marker := range automatedMarkers {
		if strings.Contains(lower, marker) {
			return "Automated"
		}
	}
	browserMarkers := []string{"mozilla", "chrome", "safari", "firefox", "edg/", "opera"}
	for _, marker := range browserMarkers {
		if strings.Contains(lower, marker) {
			return "Browser"
		}
	}
	return "Other"
}

func userAgentVersion(ua, marker string) string {
	lower := strings.ToLower(ua)
	idx := strings.Index(lower, marker)
	if idx == -1 {
		return ""
	}
	rest := ua[idx+len(marker):]
	end := 0
	for end < len(rest) && (rest[end] >= '0' && rest[end] <= '9' || rest[end] == '.' || rest[end] == '_') {
		end++
	}
	version := strings.Trim(rest[:end], "._")
	if dot := strings.Index(version, "."); dot != -1 {
		version = version[:dot]
	}
	return version
}

func userAgentOS(ua string) string {
	switch {
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		return "iOS"
	case strings.Contains(ua, "Android"):
		return "Android"
	case strings.Contains(ua, "Macintosh"):
		return "macOS"
	case strings.Contains(ua, "Windows"):
		return "Windows"
	case strings.Contains(ua, "Linux"):
		return "Linux"
	}
	return ""
}

// summarizeUserAgent turns a long browser UA string into a short label for
// the overview tables; the full string stays available as a tooltip.
func summarizeUserAgent(ua string) string {
	trimmed := strings.TrimSpace(ua)
	if trimmed == "" {
		return "(empty)"
	}
	lower := strings.ToLower(trimmed)

	var label string
	switch {
	case strings.Contains(lower, "headlesschrome/"):
		label = "HeadlessChrome " + userAgentVersion(trimmed, "headlesschrome/")
	case strings.Contains(lower, "chrome/"):
		label = "Chrome " + userAgentVersion(trimmed, "chrome/")
	case strings.Contains(lower, "firefox/"):
		label = "Firefox " + userAgentVersion(trimmed, "firefox/")
	case strings.Contains(lower, "version/") && strings.Contains(lower, "safari/"):
		label = "Safari " + userAgentVersion(trimmed, "version/")
	case strings.HasPrefix(lower, "curl/"), strings.HasPrefix(lower, "git/"), strings.HasPrefix(lower, "wget/"):
		label = trimmed
	}
	if label == "" {
		if len(trimmed) > 42 {
			return trimmed[:41] + "…"
		}
		return trimmed
	}
	if os := userAgentOS(trimmed); os != "" {
		label += " (" + os + ")"
	}
	return strings.TrimSpace(label)
}

func referrerSource(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	host := u.Hostname()
	// Ignore self-referrals from navigating around the site itself, plus
	// local development referrers.
	lowerHost := strings.ToLower(host)
	if strings.Contains(lowerHost, "andrewwillette.com") || lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") || isLocalIP(host) {
		return ""
	}
	return host
}

func requestWord(n int) string {
	if n == 1 {
		return "request"
	}
	return "requests"
}

func percentOf(count, total int) int {
	if total <= 0 || count <= 0 {
		return 0
	}
	return int(float64(count)/float64(total)*100 + 0.5)
}

func queryInt(query string, args ...any) int {
	if db == nil {
		return 0
	}
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		log.Error().Err(err).Msg("failed to query traffic insight count")
		return 0
	}
	return n
}

func windowCounts(within time.Duration) (requests int, uniqueIPs int) {
	if db == nil {
		return 0, 0
	}
	since := time.Now().UTC().Add(-within).Format(time.RFC3339)
	requests = queryInt("SELECT COUNT(*) FROM requests WHERE timestamp >= ?", since)
	uniqueIPs = queryInt("SELECT COUNT(DISTINCT ip) FROM requests WHERE timestamp >= ?", since)
	return requests, uniqueIPs
}

func getDailyTraffic() ([]DailyTraffic, int) {
	days := 14
	now := time.Now().UTC()
	start := now.AddDate(0, 0, -(days - 1))
	startKey := start.Format("2006-01-02")

	counts := make(map[string]int)
	if db != nil {
		rows, err := db.Query(`
			SELECT substr(timestamp, 1, 10) AS day, COUNT(*)
			FROM requests
			WHERE substr(timestamp, 1, 10) >= ?
			GROUP BY day
		`, startKey)
		if err != nil {
			log.Error().Err(err).Msg("failed to query daily traffic")
		} else {
			defer rows.Close()
			for rows.Next() {
				var day string
				var count int
				if err := rows.Scan(&day, &count); err != nil {
					continue
				}
				counts[day] = count
			}
		}
	}

	maxCount := 0
	for _, count := range counts {
		if count > maxCount {
			maxCount = count
		}
	}

	todayKey := now.Format("2006-01-02")
	result := make([]DailyTraffic, 0, days)
	for i := 0; i < days; i++ {
		day := start.AddDate(0, 0, i)
		key := day.Format("2006-01-02")
		count := counts[key]
		barHeight := 0
		if maxCount > 0 {
			barHeight = int(float64(count)/float64(maxCount)*100 + 0.5)
		}
		isToday := key == todayKey
		result = append(result, DailyTraffic{
			Date:      key,
			Label:     day.Format("Jan 2"),
			Count:     count,
			BarHeight: barHeight,
			ShowLabel: i%2 == 0 || i == days-1 || isToday,
			IsToday:   isToday,
		})
	}
	return result, maxCount
}

func getTopPaths(total int) []PathStat {
	if db == nil {
		return nil
	}
	rows, err := db.Query(`
		SELECT path, COUNT(*) AS count
		FROM requests
		GROUP BY path
		ORDER BY count DESC, path ASC
		LIMIT 10
	`)
	if err != nil {
		log.Error().Err(err).Msg("failed to query top paths")
		return nil
	}
	defer rows.Close()

	var paths []PathStat
	for rows.Next() {
		var p PathStat
		if err := rows.Scan(&p.Path, &p.Count); err != nil {
			continue
		}
		p.Percent = percentOf(p.Count, total)
		paths = append(paths, p)
	}
	return paths
}

func getClientStats(total int) (clients []ClientStat, categoryCounts map[string]int) {
	categoryCounts = make(map[string]int)
	if db == nil {
		return nil, categoryCounts
	}
	rows, err := db.Query(`
		SELECT COALESCE(user_agent, ''), COUNT(*) AS count
		FROM requests
		GROUP BY user_agent
		ORDER BY count DESC, user_agent ASC
	`)
	if err != nil {
		log.Error().Err(err).Msg("failed to query user agents")
		return nil, categoryCounts
	}
	defer rows.Close()

	for rows.Next() {
		var ua string
		var count int
		if err := rows.Scan(&ua, &count); err != nil {
			continue
		}
		category := classifyUserAgent(ua)
		categoryCounts[category] += count
		if len(clients) < 10 {
			clients = append(clients, ClientStat{
				UserAgent: ua,
				Display:   summarizeUserAgent(ua),
				Category:  category,
				Count:     count,
				Percent:   percentOf(count, total),
			})
		}
	}
	return clients, categoryCounts
}

func getTopIPs(total int) (ips []IPStat, localRequests int, localIPs int, remoteIPs int) {
	if db == nil {
		return nil, 0, 0, 0
	}
	rows, err := db.Query(`
		SELECT ip, COUNT(*) AS count, MAX(timestamp) AS last
		FROM requests
		GROUP BY ip
		ORDER BY count DESC, ip ASC
	`)
	if err != nil {
		log.Error().Err(err).Msg("failed to query top IPs")
		return nil, 0, 0, 0
	}
	defer rows.Close()

	for rows.Next() {
		var ip string
		var count int
		var lastStr string
		if err := rows.Scan(&ip, &count, &lastStr); err != nil {
			continue
		}
		local := isLocalIP(ip)
		if local {
			localIPs++
			localRequests += count
		} else {
			remoteIPs++
		}
		if len(ips) < 10 {
			ips = append(ips, IPStat{
				IP:      ip,
				Count:   count,
				Percent: percentOf(count, total),
				Last:    parseTimestamp(lastStr),
				Local:   local,
			})
		}
	}
	return ips, localRequests, localIPs, remoteIPs
}

func getTopReferrers(total int) []ReferrerStat {
	if db == nil {
		return nil
	}
	rows, err := db.Query(`
		SELECT COALESCE(referrer, ''), COUNT(*) AS count
		FROM requests
		WHERE referrer IS NOT NULL AND referrer != ''
		GROUP BY referrer
		ORDER BY count DESC
	`)
	if err != nil {
		log.Error().Err(err).Msg("failed to query referrers")
		return nil
	}
	defer rows.Close()

	bySource := make(map[string]int)
	for rows.Next() {
		var raw string
		var count int
		if err := rows.Scan(&raw, &count); err != nil {
			continue
		}
		source := referrerSource(raw)
		if source == "" {
			continue
		}
		bySource[source] += count
	}

	var sources []ReferrerStat
	for source, count := range bySource {
		sources = append(sources, ReferrerStat{
			Source:  source,
			Count:   count,
			Percent: percentOf(count, total),
		})
	}
	sort.Slice(sources, func(i, j int) bool {
		if sources[i].Count == sources[j].Count {
			return sources[i].Source < sources[j].Source
		}
		return sources[i].Count > sources[j].Count
	})
	if len(sources) > 10 {
		sources = sources[:10]
	}
	return sources
}

func getBusiestBucket(groupChars int, labelFormat string) (label string, count int) {
	if db == nil {
		return "", 0
	}
	query := fmt.Sprintf(`
		SELECT substr(timestamp, 1, %d) AS bucket, COUNT(*) AS count
		FROM requests
		GROUP BY bucket
		ORDER BY count DESC
		LIMIT 1
	`, groupChars)
	var bucket string
	if err := db.QueryRow(query).Scan(&bucket, &count); err != nil {
		return "", 0
	}
	layout := "2006-01-02"
	if groupChars >= 13 {
		layout = "2006-01-02T15"
	}
	t, err := time.Parse(layout, bucket)
	if err != nil {
		return bucket, count
	}
	return t.Format(labelFormat), count
}

// GetInsights builds the analytics summary shown at the top of the admin page
// from the request, suspicious-request, and failed-auth tables.
func GetInsights(suspicious []SuspiciousSummary, failedAuths []FailedAuthSummary) AdminInsights {
	total := getTotalRequestCount()
	uniqueIPs := queryInt("SELECT COUNT(DISTINCT ip) FROM requests")
	last24Requests, last24IPs := windowCounts(24 * time.Hour)
	last7Requests, last7IPs := windowCounts(7 * 24 * time.Hour)

	topPaths := getTopPaths(total)
	clients, categoryCounts := getClientStats(total)
	topIPs, localRequests, localIPs, remoteIPs := getTopIPs(total)
	referrers := getTopReferrers(total)
	daily, dailyMax := getDailyTraffic()

	suspiciousTotal := 0
	suspiciousIPSet := make(map[string]struct{})
	suspiciousPathCounts := make(map[string]int)
	for _, s := range suspicious {
		suspiciousTotal += s.Count
		suspiciousIPSet[s.IP] = struct{}{}
		suspiciousPathCounts[s.Path] += s.Count
	}
	var topSuspiciousPath string
	var topSuspiciousCount int
	for path, count := range suspiciousPathCounts {
		if count > topSuspiciousCount {
			topSuspiciousPath = path
			topSuspiciousCount = count
		}
	}

	failedAuthTotal := 0
	for _, f := range failedAuths {
		failedAuthTotal += f.Count
	}

	automatedCount := categoryCounts["Automated"]
	stats := []InsightStat{
		{Label: "Total Requests", Value: fmt.Sprintf("%d", total)},
		{Label: "Unique IPs", Value: fmt.Sprintf("%d", uniqueIPs), Hint: fmt.Sprintf("%d local, %d remote", localIPs, remoteIPs)},
		{Label: "Last 24 Hours", Value: fmt.Sprintf("%d", last24Requests), Hint: fmt.Sprintf("%d unique IPs", last24IPs)},
		{Label: "Last 7 Days", Value: fmt.Sprintf("%d", last7Requests), Hint: fmt.Sprintf("%d unique IPs", last7IPs)},
		{Label: "Automated Traffic", Value: fmt.Sprintf("%d%%", percentOf(automatedCount, total)), Hint: fmt.Sprintf("%d requests", automatedCount)},
		{Label: "Suspicious Probes", Value: fmt.Sprintf("%d", suspiciousTotal), Hint: fmt.Sprintf("%d IPs", len(suspiciousIPSet))},
		{Label: "Failed Admin Auth", Value: fmt.Sprintf("%d", failedAuthTotal), Hint: fmt.Sprintf("%d IPs", len(failedAuths))},
	}

	var highlights []string

	if total == 0 {
		highlights = append(highlights, "No traffic has been recorded yet.")
	} else {
		if last24Requests == 0 {
			highlights = append(highlights, "No traffic recorded in the last 24 hours.")
		} else {
			highlights = append(highlights, fmt.Sprintf("%d %s in the last 24 hours from %d unique IPs.", last24Requests, requestWord(last24Requests), last24IPs))
		}

		if localRequests == total {
			highlights = append(highlights, fmt.Sprintf("All %d recorded requests came from loopback or private IPs — this database currently contains only local/development traffic, not real visitors.", total))
		} else if localRequests > 0 {
			highlights = append(highlights, fmt.Sprintf("%d of %d requests (%d%%) came from loopback or private IPs — likely local/development traffic.", localRequests, total, percentOf(localRequests, total)))
		}

		if automatedCount > 0 {
			highlights = append(highlights, fmt.Sprintf("%d %s (%d%%) came from automated clients (curl, bots, headless browsers).", automatedCount, requestWord(automatedCount), percentOf(automatedCount, total)))
		}

		if len(topPaths) > 0 {
			highlights = append(highlights, fmt.Sprintf("Most requested path: %s (%d %s, %d%% of traffic).", topPaths[0].Path, topPaths[0].Count, requestWord(topPaths[0].Count), topPaths[0].Percent))
		}
		if label, count := getBusiestBucket(10, "Jan 2, 2006"); count > 0 {
			highlights = append(highlights, fmt.Sprintf("Busiest day on record: %s (%d %s).", label, count, requestWord(count)))
		}
		if label, count := getBusiestBucket(13, "Jan 2, 2006 15:00"); count > 0 {
			highlights = append(highlights, fmt.Sprintf("Busiest hour on record: %s UTC (%d %s).", label, count, requestWord(count)))
		}
		if len(referrers) > 0 {
			highlights = append(highlights, fmt.Sprintf("Top external referrer: %s (%d %s).", referrers[0].Source, referrers[0].Count, requestWord(referrers[0].Count)))
		} else {
			highlights = append(highlights, "No external referrers recorded.")
		}
	}

	if suspiciousTotal > 0 {
		highlights = append(highlights, fmt.Sprintf("%d suspicious request(s) from %d IP(s); top target %s (%d hits).", suspiciousTotal, len(suspiciousIPSet), topSuspiciousPath, topSuspiciousCount))
	} else {
		highlights = append(highlights, "No suspicious path probes recorded.")
	}
	if failedAuthTotal > 0 {
		highlights = append(highlights, fmt.Sprintf("%d failed admin auth attempt(s) from %d IP(s).", failedAuthTotal, len(failedAuths)))
	} else {
		highlights = append(highlights, "No failed admin auth attempts recorded.")
	}

	return AdminInsights{
		Stats:      stats,
		Highlights: highlights,
		Daily:      daily,
		DailyMax:   dailyMax,
		TopPaths:   topPaths,
		TopClients: clients,
		TopIPs:     topIPs,
		Referrers:  referrers,
	}
}

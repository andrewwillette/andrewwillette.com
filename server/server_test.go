package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrewwillette/keyofday/key"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/require"

	"github.com/andrewwillette/andrewwillettedotcom/config"
	"github.com/andrewwillette/andrewwillettedotcom/server/traffic"
)

func TestHandleAdminPage(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "traffic.db")
	require.NoError(t, traffic.InitDB(dbPath))
	config.C.TrafficDBPath = dbPath
	traffic.RecordRequest("/", "8.8.8.8", "curl/8.7.1", "https://example.com")
	traffic.RecordRequest("/music", "8.8.8.8", "Mozilla/5.0 Chrome/155.0.0.0 Safari/537.36", "")
	traffic.RecordRequest("/wp-login.php", "8.8.4.4", "curl/8.7.1", "")

	e := echo.New()
	e.Renderer = newTemplateRenderer()
	req := httptest.NewRequest(http.MethodGet, "/admin/traffic", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	require.NoError(t, traffic.HandleAdminPage(c))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	require.Contains(t, body, "What's Going On")
	require.Contains(t, body, "Top Pages")
	require.Contains(t, body, "Clients")
	require.Contains(t, body, "Top IPs")
	require.Contains(t, body, "Traffic - Last 14 Days")
	require.Contains(t, body, "Recent Requests")
	require.Contains(t, body, "Most requested path: /")
	require.Contains(t, body, "Automated")
}

func TestHandleHomePage(t *testing.T) {
	e := echo.New()
	e.Renderer = newTemplateRenderer()
	req := httptest.NewRequest(http.MethodGet, "/", strings.NewReader(""))
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	err := handleHomePage(c)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "Andrew Willette")
	require.Contains(t, rec.Body.String(), "Madison, Wisconsin")
}

func TestHandleResumePage(t *testing.T) {
	e := echo.New()
	e.Renderer = newTemplateRenderer()
	req := httptest.NewRequest(http.MethodGet, "/", strings.NewReader(""))
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	err := handleResumePage(c)
	require.NoError(t, err)
	require.Equal(t, http.StatusPermanentRedirect, rec.Code)
}

func TestHandleKeyOfDayPage(t *testing.T) {
	e := echo.New()
	e.Renderer = newTemplateRenderer()
	req := httptest.NewRequest(http.MethodGet, "/", strings.NewReader(""))
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	err := handleKeyOfDayPage(c)
	require.NoError(t, err)
	require.Contains(t, rec.Body.String(), key.TodaysKey())
}

func BenchmarkHandleHomePage(b *testing.B) {
	e := echo.New()
	e.Renderer = newTemplateRenderer()
	req := httptest.NewRequest(http.MethodGet, "/", strings.NewReader(""))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	for n := 0; n < b.N; n++ {
		err := handleResumePage(c)
		require.NoError(b, err)
	}
}

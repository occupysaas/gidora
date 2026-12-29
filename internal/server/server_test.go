package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/occupysaas/gidora/internal/issues"
)

func get(t *testing.T, app fs.FS, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	handler, err := New(Config{App: app})
	if err != nil {
		t.Fatal(err)
	}
	handler.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestRoutes(t *testing.T) {
	t.Parallel()
	app := fstest.MapFS{
		"index.html":       {Data: []byte("<p>the app</p>")},
		"assets/app-1a.js": {Data: []byte("run()")},
	}
	tests := []struct {
		name, method, path string
		status             int
		body, cache        string
	}{
		{"health", "GET", "/healthz", 200, `"status":"ok"`, "no-store"},
		{"server information without signing in", "GET", "/rest/api/3/serverInfo", 200, `"deploymentType":"Cloud"`, "no-store"},
		{"home", "GET", "/", 200, "the app", "no-cache"},
		{"index by name", "GET", "/index.html", 200, "the app", "no-cache"},
		{"app route", "GET", "/browse/DEMO-1", 200, "the app", "no-cache"},
		{"asset", "GET", "/assets/app-1a.js", 200, "run()", "public, max-age=31536000, immutable"},
		{"missing asset", "GET", "/assets/old.js", 404, "", ""},
		{"asset directory", "GET", "/assets/", 200, "the app", "no-cache"},
		{"missing API path", "GET", "/rest/api/3/nothing", 404, `"errorMessages"`, "no-store"},
		{"missing API path by POST", "POST", "/rest/api/3/nothing", 404, `"errorMessages"`, "no-store"},
		{"page by POST", "POST", "/", 405, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := get(t, app, tt.method, tt.path)
			if rec.Code != tt.status {
				t.Errorf("status = %d, want %d", rec.Code, tt.status)
			}
			if !strings.Contains(rec.Body.String(), tt.body) {
				t.Errorf("body = %q, want it to contain %q", rec.Body, tt.body)
			}
			if got := rec.Header().Get("Cache-Control"); got != tt.cache {
				t.Errorf("Cache-Control = %q, want %q", got, tt.cache)
			}
			if rec.Header().Get("Content-Security-Policy") == "" {
				t.Error("no Content-Security-Policy")
			}
		})
	}
}

func TestSecureHeaders(t *testing.T) {
	t.Parallel()
	for site, want := range map[string]string{"": "", "http://127.0.0.1:8080": "", "https://gidora.example.com": "max-age=31536000"} {
		handler, err := New(Config{App: fstest.MapFS{"index.html": {}}, URL: site})
		if err != nil {
			t.Fatal(err)
		}
		// Also on errors and API answers.
		for _, path := range []string{"/", "/assets/missing.js", "/rest/api/3/nothing"} {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
			if got := rec.Header().Get("Strict-Transport-Security"); got != want {
				t.Errorf("%q %s: Strict-Transport-Security = %q, want %q", site, path, got, want)
			}
			for _, name := range []string{"Content-Security-Policy", "Cross-Origin-Resource-Policy", "Permissions-Policy", "Referrer-Policy", "X-Content-Type-Options"} {
				if rec.Header().Get(name) == "" {
					t.Errorf("%q %s: no %s", site, path, name)
				}
			}
		}
	}
}

func TestWebAppNotBuilt(t *testing.T) {
	t.Parallel()
	rec := get(t, fstest.MapFS{".gitkeep": {}}, "GET", "/")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "npm run build") {
		t.Errorf("got %d %q, want 503 that says how to build", rec.Code, rec.Body)
	}
}

func TestServerInfoVersion(t *testing.T) {
	t.Parallel()
	for version, want := range map[string][]int32{"dev": {0, 0, 0}, "0.1.0-rc.1": {0, 1, 0}, "1.20.3": {1, 20, 3}} {
		data, err := json.Marshal(serverInfo("http://example.com", version))
		var info struct {
			Version, ServerTime string
			VersionNumbers      []int32
		}
		if err != nil || json.Unmarshal(data, &info) != nil || info.Version != version || !slices.Equal(info.VersionNumbers, want) {
			t.Errorf("%s: %s, %v, want %v", version, data, err, want)
		}
		if _, err := time.Parse(issues.TimeFormat, info.ServerTime); err != nil {
			t.Error(err)
		}
	}
}

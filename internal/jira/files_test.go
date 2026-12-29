package jira

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/occupysaas/gidora/internal/jira/jiratest"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

func TestFileRedirect(t *testing.T) {
	var hits atomic.Int64
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Referer") != "" {
			t.Error("forwarded private header")
		}
		hits.Add(1)
		_, _ = io.WriteString(w, "notes")
	}))
	defer other.Close()
	conn, err := fileTransport(false).DialContext(t.Context(), "tcp", other.Listener.Addr().String())
	if err == nil {
		conn.Close()
		t.Fatal("connected to a loopback address")
	}
	if !errors.Is(err, unsafeRedirect) {
		t.Fatal(err)
	}
	for _, target := range []string{other.URL, "https://10.0.0.1/private", "https://[fd00::1]/private", "/again", "http://example.org/private"} {
		c := fake(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, _, ok := r.BasicAuth(); !ok {
				t.Error("missing site credentials")
			}
			w.Header().Set("Set-Cookie", "session=unused")
			http.Redirect(w, r, target, 303)
		}))
		res, err := c.openFile(t.Context(), "101")
		if res != nil {
			res.Body.Close()
		}
		if target == other.URL {
			if err != nil || hits.Load() != 1 {
				t.Fatal(err)
			}
		} else if err == nil || strings.Contains(err.Error(), "private") {
			t.Error("unsafe redirect")
		}
		if _, err := c.openFile(t.Context(), "../other"); err == nil {
			t.Error("accepted path")
		}
	}
	for _, address := range []string{"127.0.0.1", "::1", "::", "::ffff:192.168.1.1", "fe80::1", "169.254.1.2", "fd00::1", "0.0.0.0", "100.100.100.200", "64:ff9b::a9fe:a9fe"} {
		if publicAddress(netip.MustParseAddr(address), false) {
			t.Errorf("allowed %s", address)
		}
	}
}

func TestFileReport(t *testing.T) {
	for _, limit := range []int64{5, 0} {
		db := storetest.New(t)
		ctx := t.Context()
		if _, err := db.Exec(ctx, "INSERT INTO users(email,display_name,password_hash,administrator) VALUES ('ada@example.com','Ada Bello','',true)"); err != nil {
			t.Fatal(err)
		}
		site := &jiratest.Site{Extended: true}
		for _, id := range []string{"501", "502", "503", "504", "505"} {
			site.ExtraFiles = append(site.ExtraFiles, map[string]any{"id": id, "size": 2, "filename": "bad\n" + id, "created": "2026-12-25T12:00:00Z", "author": map[string]string{"accountId": "ada"}})
		}
		for n := 0; n < 17; n++ {
			site.ExtraFiles = append(site.ExtraFiles, map[string]any{"id": strconv.Itoa(600 + n), "size": 6, "filename": "large"})
		}
		var retries atomic.Int64
		c := fake(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/watchers") {
				w.WriteHeader(403)
				return
			}
			if strings.Contains(r.URL.Path, "attachment/content/") {
				if limit == 0 {
					t.Error("download when disabled")
				}
				switch r.URL.Path {
				case platform + "attachment/content/501":
					_, _ = io.WriteString(w, "x")
					return
				case platform + "attachment/content/502":
					_, _ = io.WriteString(w, "xxx")
					return
				case platform + "attachment/content/503":
					w.WriteHeader(403)
					return
				case platform + "attachment/content/505":
					if retries.Add(1) == 1 {
						w.Header().Set("Retry-After", "0")
						w.WriteHeader(429)
						return
					}
					_, _ = io.WriteString(w, "ok")
					return
				case platform + "attachment/content/103":
					t.Error("requested oversized file")
				}
			}
			site.ServeHTTP(w, r)
		}))
		c.FileLimit = limit
		var out strings.Builder
		if err := c.Check(ctx, []string{"SHOP"}, "", nil, &out); err != nil {
			t.Fatal(err)
		}
		if limit > 0 && !strings.Contains(strings.Join(strings.Fields(out.String()), " "), "Files too large 18") {
			t.Fatal(out.String())
		}
		out.Reset()
		if err := c.Import(ctx, []string{"SHOP"}, "", "", db, &out); err != nil {
			t.Fatal(err)
		}
		if strings.Count(out.String(), "Jira denied access to watchers") != 1 {
			t.Fatal(out.String())
		}
		if limit == 0 {
			if strings.Count(out.String(), "Files are turned off") != 1 {
				t.Fatal(out.String())
			}
			continue
		}
		for _, want := range []string{"SHOP-1", "bad 501", "bad 502", "bad 503", "bad 504", "SHOP-3", "too large", "404", "403", "wrong size", "25 files processed, 3 imported", "files of 2 issues done", "MiB"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("missing %q in %s", want, out.String())
			}
		}
		var ok bool
		if err := db.QueryRow(ctx, "SELECT count(*)=3 AND bool_and(created_at IS NOT NULL) FROM attachments").Scan(&ok); err != nil || !ok || retries.Load() != 2 {
			t.Fatalf("wrong files: %v", err)
		}
	}
}

type interruptedFile struct{ cancel context.CancelFunc }

func (f interruptedFile) Read([]byte) (int, error) { f.cancel(); return 0, context.Canceled }

type fileRoundTrip func(*http.Request) (*http.Response, error)

func (f fileRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestStopDuringFile(t *testing.T) {
	ctx := t.Context()
	db := storetest.New(t)
	if _, err := db.Exec(ctx, "INSERT INTO users(email,display_name,password_hash,administrator) VALUES ('ada@example.com','Ada Bello','',true)"); err != nil {
		t.Fatal(err)
	}
	site := &jiratest.Site{Extended: true}
	var watches atomic.Int64
	c := fake(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/watchers") {
			watches.Add(1)
			if strings.Contains(r.URL.Path, "SHOP-1") {
				w.WriteHeader(403)
				return
			}
			_, _ = io.WriteString(w, `{"watchers":[{"accountId":"only-watches","displayName":"Mei Tanaka"}]}`)
			return
		}
		site.ServeHTTP(w, r)
	}))
	run, cancel := context.WithCancel(ctx)
	defer cancel()
	transport := c.FileTransport
	c.FileTransport = fileRoundTrip(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/103") {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(io.MultiReader(strings.NewReader(strings.Repeat("a", 512<<10)), interruptedFile{cancel}))}, nil
		}
		return transport.RoundTrip(r)
	})
	var out strings.Builder
	start := func(ctx context.Context) error { out.Reset(); return c.Import(ctx, []string{"SHOP"}, "", "", db, &out) }
	if err := start(run); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM attachments a JOIN attachment_pieces p ON p.attachment_id=a.id WHERE a.created_at IS NULL").Scan(&n); err != nil || n != 1 {
		t.Fatalf("partial pieces %d: %v", n, err)
	}
	c.FileTransport = transport
	if err := start(ctx); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM users u JOIN issue_watchers w USING(account_id)
 WHERE w.watching AND NOT u.active AND u.email='only-watches@jira.invalid')`).Scan(&ok); err != nil || !ok || !strings.Contains(out.String(), "Jira denied access to watchers") {
		t.Fatalf("watcher resume: %v, %s", err, out.String())
	}
	if err := db.QueryRow(ctx, "SELECT count(*) FROM attachments").Scan(&n); err != nil || n != 3 || watches.Load() != 2 {
		t.Fatalf("files %d, requests %d: %v", n, watches.Load(), err)
	}
}

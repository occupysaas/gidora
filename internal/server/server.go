// Package server is Gidora's HTTP surface: the health check, the API and the web
// app.
package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/netip"
	"path"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/attachments"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/automation"
	"github.com/occupysaas/gidora/internal/avatars"
	"github.com/occupysaas/gidora/internal/boards"
	"github.com/occupysaas/gidora/internal/cards"
	"github.com/occupysaas/gidora/internal/comments"
	"github.com/occupysaas/gidora/internal/components"
	"github.com/occupysaas/gidora/internal/dashboards"
	"github.com/occupysaas/gidora/internal/devinfo"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/filters"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/issuetypes"
	"github.com/occupysaas/gidora/internal/jira"
	"github.com/occupysaas/gidora/internal/linktypes"
	"github.com/occupysaas/gidora/internal/mail"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/notifications"
	"github.com/occupysaas/gidora/internal/priorities"
	"github.com/occupysaas/gidora/internal/projects"
	"github.com/occupysaas/gidora/internal/properties"
	"github.com/occupysaas/gidora/internal/resolutions"
	"github.com/occupysaas/gidora/internal/s3"
	"github.com/occupysaas/gidora/internal/schemes"
	"github.com/occupysaas/gidora/internal/search"
	"github.com/occupysaas/gidora/internal/trash"
	"github.com/occupysaas/gidora/internal/users"
	"github.com/occupysaas/gidora/internal/versions"
	"github.com/occupysaas/gidora/internal/webhooks"
	"github.com/occupysaas/gidora/internal/workflows"
)

// Config is what the server needs.
type Config struct {
	// App holds the built web app, with index.html at its root.
	App fs.FS
	DB  *pgxpool.Pool
	// URL is the site's public address without a final slash. If it's empty,
	// links use the address of each request.
	URL string
	// Version is Gidora's own, such as 0.1.0-rc.1, or dev.
	Version string
	// OIDC lists the sign-in providers, in the order of their buttons.
	OIDC []auth.OIDCConfig
	// Mail is nil if email isn't set up.
	Mail *mail.Sender
	// Proxies are the networks of proxies whose X-Forwarded-For is true.
	Proxies []netip.Prefix
	// FileLimit is the largest attachment in bytes. With 0 nobody can add any.
	FileLimit int64
	// S3 is the bucket that files move to. Nil keeps every file in the database.
	S3 *s3.Client
	// S3KeepDays is how many days an object stays in storage after its file
	// is deleted. With 0 it is 7.
	S3KeepDays int
	Jira       *jira.Runner
	// Live is nil if pages can't hear of news and have to ask.
	Live *notifications.Live
	// Webhooks is nil if nothing sends their events from here.
	Webhooks *webhooks.Service
	// Automation is nil if no rules run from here.
	Automation *automation.Service
}

// New returns the handler for the whole site.
func New(c Config) (http.Handler, error) {
	if c.DB != nil && c.S3 == nil {
		var stored bool
		if err := c.DB.QueryRow(context.Background(), "SELECT EXISTS (SELECT 1 FROM attachments WHERE storage_key IS NOT NULL)").Scan(&stored); err != nil {
			return nil, err
		}
		if stored {
			return nil, errors.New("The database has files in storage, but GIDORA_S3_URL is not set. Set GIDORA_S3_URL, GIDORA_S3_REGION, GIDORA_S3_ACCESS_KEY and GIDORA_S3_SECRET_KEY, or restore a backup from before files moved to storage.")
		}
	}
	origin := func(r *http.Request) string {
		if c.URL != "" {
			return c.URL
		}
		return "http://" + r.Host
	}
	// Browsers send the session cookie by themselves, so another site must not
	// be able to make them change anything here.
	crossOrigin := http.NewCrossOriginProtection()
	if c.URL != "" {
		if err := crossOrigin.AddTrustedOrigin(c.URL); err != nil {
			return nil, err
		}
	}
	crossOrigin.SetDenyHandler(httpapi.Handle(func(http.ResponseWriter, *http.Request) error {
		return httpapi.Fail(http.StatusForbidden, "Requests from another site are not allowed.")
	}))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpapi.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	accounts := &auth.Service{DB: c.DB, Origin: origin, Mail: c.Mail, Proxies: c.Proxies}
	accounts.Routes(mux)
	accounts.OAuthRoutes(mux)
	devinfo.Routes(mux, accounts)
	cards.Routes(mux, accounts)
	administration(mux, accounts, c.FileLimit > 0)
	workflows.Routes(mux, accounts)
	if err := accounts.OIDCRoutes(mux, c.URL, c.OIDC); err != nil {
		return nil, err
	}
	projectList := &projects.Service{DB: c.DB, Auth: accounts}
	projectList.Routes(mux)
	projectList.RoleRoutes(mux)
	projectList.RoleAdminRoutes(mux)
	trash.Routes(mux, accounts, projectList)
	accounts.PeopleRoutes(mux)
	accounts.OIDCAdminRoutes(mux)
	accounts.EmailRoutes(mux)
	if c.Jira == nil {
		c.Jira = &jira.Runner{}
	}
	c.Jira.Routes(mux, accounts, c.FileLimit)
	schemes.Routes(mux, accounts, projectList)
	schemes.SecurityRoutes(mux, accounts, projectList)
	schemes.NotificationRoutes(mux, accounts, projectList)
	commentList := &comments.Service{DB: c.DB, Auth: accounts}
	issueList := &issues.Service{DB: c.DB, Auth: accounts, Projects: projectList, Comments: commentList.Field}
	issueList.Routes(mux)
	issueList.MoveRoutes(mux)
	issueList.WatchRoutes(mux)
	issueList.BulkRoutes(mux)
	issueList.VoteRoutes(mux)
	issueList.WorklogRoutes(mux)
	if c.Webhooks == nil {
		c.Webhooks = &webhooks.Service{DB: c.DB}
	}
	c.Webhooks.Routes(mux, accounts, issueList)
	c.Webhooks.AppRoutes(mux)
	if c.Automation == nil {
		c.Automation = &automation.Service{DB: c.DB}
	}
	c.Automation.Hooks = c.Webhooks
	c.Automation.Routes(mux, accounts, projectList, issueList)
	perms := permissions{issueList}
	mux.HandleFunc("GET /rest/api/3/permissions", accounts.Require(allPermissions))
	mux.HandleFunc("GET /rest/api/3/mypermissions", accounts.Require(perms.mine))
	mux.HandleFunc("POST /rest/api/3/permissions/check", accounts.Require(perms.bulk))
	mux.HandleFunc("POST /rest/api/3/permissions/project", accounts.Require(perms.permitted))
	search.Routes(mux, issueList)
	fields.Routes(mux, accounts, issues.SystemFields, issues.CheckDefault)
	fields.ScreenRoutes(mux, accounts)
	fields.PublishedScreens(mux, accounts)
	fields.Associations(mux, accounts, issues.SystemFields)
	search.ReplaceOption(mux, accounts)
	dashboards.Routes(mux, accounts)
	filters.Routes(mux, accounts, issues.SystemFields)
	notifications.Routes(mux, accounts, c.Live)
	commentList.Routes(mux)
	(&attachments.Service{DB: c.DB, Auth: accounts, Limit: c.FileLimit, Store: c.S3, KeepDays: c.S3KeepDays}).Routes(mux)
	(&avatars.Service{DB: c.DB, Auth: accounts}).Routes(mux)
	boardList := &boards.Service{DB: c.DB, Auth: accounts, Issues: issueList}
	boardList.Routes(mux)
	boardList.OperationRoutes(mux)
	boardList.BacklogRoutes(mux)
	boardList.SprintRoutes(mux)
	boardList.EstimateRoutes(mux)
	(&metadata.Service{DB: c.DB, Auth: accounts}).Routes(mux)
	resolutions.Routes(mux, accounts)
	issuetypes.Routes(mux, accounts)
	priorities.Routes(mux, accounts)
	linktypes.Routes(mux, accounts)
	issueList.LinkRoutes(mux)
	issueList.WebLinkRoutes(mux)
	propertyList := &properties.Service{DB: c.DB, Auth: accounts}
	propertyList.Routes(mux)
	issueParts(mux, map[string]issuePart{
		"worklog":    {"id", accounts.Require(issueList.GetWorklog)},
		"comment":    {"id", accounts.Require(commentList.Get)},
		"remotelink": {"linkId", accounts.Require(issueList.GetWebLinks)},
		"properties": {"propertyKey", accounts.Require(propertyList.GetIssue)},
	})
	// The bulk property change and delete live at
	// /rest/api/3/issue/properties/{propertyKey}, which collides with the
	// literal assignee and watchers routes of an issue: ServeMux couldn't
	// choose between them, so both share a {part} route.
	mux.HandleFunc("PUT /rest/api/3/issue/{issueIdOrKey}/{part}", accounts.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		if r.PathValue("issueIdOrKey") == "properties" {
			r.SetPathValue("propertyKey", r.PathValue("part"))
			return propertyList.BulkSet(w, r, u)
		}
		return httpapi.Fail(http.StatusNotFound, "There is nothing at this address.")
	}))
	mux.HandleFunc("DELETE /rest/api/3/issue/{issueIdOrKey}/{part}", accounts.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		if r.PathValue("issueIdOrKey") == "properties" {
			r.SetPathValue("propertyKey", r.PathValue("part"))
			return propertyList.BulkDelete(w, r, u)
		}
		return httpapi.Fail(http.StatusNotFound, "There is nothing at this address.")
	}))
	components.Routes(mux, accounts, projectList)
	issueList.ComponentRoutes(mux)
	versions.Routes(mux, accounts, projectList)
	issueList.VersionRoutes(mux)
	(&users.Service{DB: c.DB, Auth: accounts, Projects: projectList, Issues: issueList}).Routes(mux)
	mux.HandleFunc("GET /rest/api/3/serverInfo", func(w http.ResponseWriter, r *http.Request) {
		httpapi.JSON(w, http.StatusOK, serverInfo(origin(r), c.Version))
	})
	version2(mux)
	// API paths never fall back to the web app: a client that asks for a
	// missing endpoint must not get a page with status 200.
	mux.HandleFunc("/rest/", httpapi.Handle(func(http.ResponseWriter, *http.Request) error {
		return httpapi.Fail(http.StatusNotFound, "There is nothing at this address.")
	}))
	mux.Handle("/", webApp(c.App))
	return inTime(secureHeaders(crossOrigin.Handler(mux), strings.HasPrefix(c.URL, "https://")), grace), nil
}

// serverInfo says "Cloud" because clients use it to choose which API to speak.
func serverInfo(origin, version string) any {
	kind, title := "Cloud", "Gidora"
	// Clients expect three numbers, so dev has 0, 0, 0.
	numbers := make([]int32, 3)
	_, _ = fmt.Sscanf(version, "%d.%d.%d", &numbers[0], &numbers[1], &numbers[2])
	return struct {
		api.ServerInformation
		ServerTime string `json:"serverTime"`
	}{api.ServerInformation{
		BaseUrl: &origin, DisplayUrl: &origin, DeploymentType: &kind, ServerTitle: &title,
		Version: &version, VersionNumbers: &numbers,
	}, time.Now().UTC().Format(issues.TimeFormat)}
}

// webApp serves the built files. Any other path gets index.html, because the
// web app does its own routing.
func webApp(app fs.FS) http.Handler {
	files := http.FileServerFS(app)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(app, name); err == nil && !info.IsDir() && name != "index.html" {
			if strings.HasPrefix(name, "assets/") {
				// Vite puts a content hash in these names.
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			files.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		index, err := fs.ReadFile(app, "index.html")
		if err != nil {
			http.Error(w, "The web app has not been built. Run `npm run build` in web/ and build the server again.", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}

// secureHeaders limits what a page can load and who can use it. https is for a
// site with such an address: browsers then never go there without it.
func secureHeaders(next http.Handler, https bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=(), payment=(), usb=()")
		if https {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// issuePart reads one part of an issue, and calls its ID by this name.
type issuePart struct {
	id  string
	get http.HandlerFunc
}

// issueParts routes such as GET issue/{issueIdOrKey}/comment/{id}. With the
// part in the pattern, ServeMux couldn't choose between that and
// issue/createmeta/{projectIdOrKey}/issuetypes, and refuses to start.
func issueParts(mux *http.ServeMux, parts map[string]issuePart) {
	mux.HandleFunc("GET /rest/api/3/issue/{issueIdOrKey}/{part}/{partId}", httpapi.Handle(func(w http.ResponseWriter, r *http.Request) error {
		part, ok := parts[r.PathValue("part")]
		if !ok {
			return httpapi.Fail(http.StatusNotFound, "There is nothing at this address.")
		}
		r.SetPathValue(part.id, r.PathValue("partId"))
		r.Pattern = "GET /rest/api/3/issue/{issueIdOrKey}/" + r.PathValue("part") + "/{" + part.id + "}"
		part.get(w, r)
		return nil
	}))
}

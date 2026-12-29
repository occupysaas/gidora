package issues

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// WebLinkRoutes adds links from one issue to pages outside Gidora, apart from
// reading one: the server routes that to GetWebLinks, see issueParts.
func (s *Service) WebLinkRoutes(mux *http.ServeMux) {
	const path = "/rest/api/3/issue/{issueIdOrKey}/remotelink"
	const one = path + "/{linkId}"
	mux.HandleFunc("GET "+path, s.Auth.Require(s.GetWebLinks))
	for _, route := range []string{"POST " + path, "PUT " + one, "DELETE " + path, "DELETE " + one} {
		mux.HandleFunc(route, s.Auth.Require(s.changeWebLink))
	}
}

// WebAddress tells whether raw is a complete address of a page that is safe to link.
func WebAddress(raw string) bool {
	if utf8.RuneCountInString(raw) > 2048 || strings.Contains(raw, "\\") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Hostname() == "" || strings.Contains(u.Host, "%") {
		return false
	}
	if strings.HasPrefix(u.Host, "[") {
		ip, err := netip.ParseAddr(u.Hostname())
		if err != nil || !ip.Is6() {
			return false
		}
	} else if strings.ContainsAny(u.Hostname(), "[]:") {
		return false
	}
	if port := u.Port(); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return false
		}
	}
	return true
}

func validGlobalID(id string) bool {
	return strings.TrimSpace(id) != "" && utf8.RuneCountInString(id) <= 255 && !strings.ContainsRune(id, 0)
}

func readWebLink(w http.ResponseWriter, r *http.Request) (api.RemoteIssueLinkRequest, error) {
	in, err := httpapi.Read[api.RemoteIssueLinkRequest](w, r)
	if err != nil {
		return in, err
	}
	return in, invalid(CheckWebLink(&in))
}

// CheckWebLink returns what is wrong with a link, by field.
func CheckWebLink(in *api.RemoteIssueLinkRequest) map[string]string {
	in.AdditionalProperties = nil
	errs := map[string]string{}
	if in.GlobalId != nil && !validGlobalID(*in.GlobalId) {
		errs["globalId"] = "Use 1 to 255 characters."
	}
	o := in.Object
	if strings.TrimSpace(o.Title) == "" || strings.ContainsAny(o.Title, "\r\n\x00") || utf8.RuneCountInString(o.Title) > 255 {
		errs["object.title"] = "Use 1 to 255 characters on one line."
	}
	check := func(key string, raw *string) {
		if raw != nil && !WebAddress(*raw) {
			errs[key] = "Use an HTTP or HTTPS address of up to 2048 characters with a host and no credentials."
		}
	}
	check("object.url", &o.Url)
	icon := func(key string, i *api.Icon) {
		if i != nil {
			check(key+".link", i.Link)
			check(key+".url16x16", i.Url16x16)
		}
	}
	icon("object.icon", o.Icon)
	if o.Status != nil {
		icon("object.status.icon", o.Status.Icon)
	}
	data, err := json.Marshal(in)
	if err != nil || len(data) > 16*1024 {
		errs["object"] = "Use at most 16 KiB for a web link."
	}
	return errs
}

type webKey struct {
	id     *int64
	global *string
}

func webLookup(r *http.Request) (webKey, error) {
	if r.PathValue("linkId") != "" {
		id, err := linkID(r)
		return webKey{id: &id}, err
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return webKey{}, httpapi.Invalid(map[string]string{"globalId": "Escape reserved characters in the global ID."})
	}
	if q.Has("globalId") || r.Method == http.MethodDelete {
		id := q.Get("globalId")
		if !validGlobalID(id) || len(q["globalId"]) != 1 {
			return webKey{}, httpapi.Invalid(map[string]string{"globalId": "Send one global ID of 1 to 255 characters."})
		}
		return webKey{global: &id}, nil
	}
	return webKey{}, nil
}

func webLinks(ctx context.Context, db metadata.Querier, u auth.User, issueID int64, key webKey) ([]api.RemoteIssueLink, error) {
	rows, err := db.Query(ctx, `SELECT l.id, l.data FROM web_links l JOIN issues i ON i.id = l.issue_id
		WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2")+`
		AND ($3::bigint IS NULL OR l.id = $3) AND ($4::text IS NULL OR l.data->>'globalId' = $4)
		ORDER BY l.id`, issueID, u.AccountID, key.id, key.global)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.RemoteIssueLink, error) {
		var l api.RemoteIssueLink
		var id int64
		err := row.Scan(&id, &l)
		l.Id = &id
		return l, err
	})
}

// GetWebLinks answers with every link of an issue, or with the one that the
// request names by linkId or globalId.
func (s *Service) GetWebLinks(w http.ResponseWriter, r *http.Request, u auth.User) error {
	i, err := find(r, s.DB, u)
	if err != nil {
		return err
	}
	key, err := webLookup(r)
	if err != nil {
		return err
	}
	all, err := webLinks(r.Context(), s.DB, u, i.id, key)
	if err != nil {
		return err
	}
	base := selfLink(s.Auth.Origin(r), i.id)
	for n, l := range all {
		all[n].Self = new(fmt.Sprintf("%s/remotelink/%d", base, *l.Id))
	}
	if key.id != nil || key.global != nil {
		if len(all) == 0 {
			return errLinkNotFound
		}
		httpapi.JSON(w, http.StatusOK, all[0])
	} else {
		httpapi.JSON(w, http.StatusOK, all)
	}
	return nil
}

func (s *Service) changeWebLink(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	i, err := find(r, s.DB, u)
	if err != nil {
		return err
	}
	var in api.RemoteIssueLinkRequest
	var key webKey
	if r.Method != http.MethodDelete {
		in, err = readWebLink(w, r)
		if err != nil {
			return err
		}
	}
	if r.Method == http.MethodPost {
		key.global = in.GlobalId
	} else {
		key, err = webLookup(r)
		if err != nil {
			return err
		}
	}
	var id int64
	status := http.StatusNoContent
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := access.RequireOnIssue(ctx, tx, u.AccountID, i.projectID, i.id, access.LinkIssues); err != nil {
			return err
		}
		var old api.RemoteIssueLink
		if key.id != nil || key.global != nil {
			found, err := webLinks(ctx, tx, u, i.id, key)
			if err != nil {
				return err
			}
			if len(found) > 0 {
				old = found[0]
				id = *old.Id
			} else if r.Method != http.MethodPost {
				return errLinkNotFound
			}
		}
		if r.Method == http.MethodPost {
			status = http.StatusOK
		}
		change := Change{Field: "RemoteIssueLink"}
		if old.Id != nil {
			change.From = strconv.FormatInt(id, 10)
			change.FromText = webText(*old.Object)
		}
		switch {
		case r.Method == http.MethodDelete:
			_, err := tx.Exec(ctx, `DELETE FROM web_links l USING issues i
				WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2")+` AND l.issue_id = i.id AND l.id = $3`, i.id, u.AccountID, id)
			if err != nil {
				return err
			}
		case old.Id == nil:
			// RequireOnIssue holds the issue lock through the count and insert.
			err := tx.QueryRow(ctx, `INSERT INTO web_links (issue_id, data)
				SELECT i.id, $3 FROM issues i WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2")+`
				AND (SELECT count(*) FROM web_links l WHERE l.issue_id = i.id) < 200 RETURNING id`, i.id, u.AccountID, in).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return httpapi.Invalid(map[string]string{"links": "An issue can have at most 200 web links."})
			}
			if err != nil {
				return err
			}
			status = http.StatusCreated
		default:
			tag, err := tx.Exec(ctx, `UPDATE web_links l SET data = $4 FROM issues i
				WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2")+`
				AND l.issue_id = i.id AND l.id = $3 AND l.data <> $4`, i.id, u.AccountID, id, in)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return nil
			}
		}
		if r.Method != http.MethodDelete {
			change.To = strconv.FormatInt(id, 10)
			change.ToText = webText(in.Object)
		}
		if err := Touch(ctx, tx, u, []int64{i.id}); err != nil {
			return err
		}
		_, err := Record(ctx, tx, i.id, u, change)
		return err
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "web_links_global" {
		return httpapi.Invalid(map[string]string{"globalId": "Another link has this global ID."})
	}
	if errors.As(err, &pg) && pg.Code == "22P05" {
		return httpapi.Invalid(map[string]string{"object": "Remove the zero characters."})
	}
	if err != nil {
		return err
	}
	if status == http.StatusNoContent {
		w.WriteHeader(status)
	} else {
		self := fmt.Sprintf("%s/remotelink/%d", selfLink(s.Auth.Origin(r), i.id), id)
		httpapi.JSON(w, status, api.RemoteIssueLinkIdentifies{Id: &id, Self: &self})
	}
	return nil
}

func webText(o api.RemoteObject) string { return o.Title + " (" + o.Url + ")" }

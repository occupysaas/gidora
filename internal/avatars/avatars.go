// Package avatars keeps the pictures of projects, issue types, priorities and
// people, and answers their operations. A picture is a number: the fixed
// drawings are 1 to 13 (1 to 6 for priorities) and uploaded pictures 10000 and
// up. See docs/designs/a16-project-details.md.
package avatars

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/attachments"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/pictures"
)

const (
	// maxUpload is the largest picture that is read, in bytes.
	maxUpload = 2 << 20
	// stored is the side of an uploaded picture as it is kept, in pixels.
	stored = 128
	// maxUploads is how many pictures of its own an owner can have.
	maxUploads = 20
	// maxPeople is how many people one request can ask about.
	maxPeople = 100
)

// kind is a type of owner and where its pictures are.
type kind struct {
	column  string // the owner's column in avatars
	table   string // the owners
	key     string // their ID
	cast    string // the type of the ID
	avatar  string // the owner's column that names its picture
	visible string // the function that returns the IDs that a viewer sees
	upload  bool   // whether it can have pictures of its own
}

var kinds = map[string]kind{
	"project":   {"project_id", "projects", "id", "bigint", "avatar_id", "visible_projects", true},
	"issuetype": {"issue_type_id", "issue_types", "id", "integer", "avatar_id", "visible_issue_types", true},
	"priority":  {"priority_id", "priorities", "id", "integer", "icon", "visible_priorities", true},
	// People choose from the fixed drawings.
	"user": {"account_id", "users", "account_id", "text", "avatar_id", "visible_users", false},
}

var (
	errNotFound   = httpapi.Fail(http.StatusNotFound, "The avatar was not found.")
	errNoOwner    = httpapi.Fail(http.StatusNotFound, "What the avatar belongs to was not found.")
	errAdminsOnly = httpapi.Fail(http.StatusForbidden, "Only server administrators can add and delete these avatars.")
	errFixed      = httpapi.Fail(http.StatusBadRequest, "The fixed avatars can't be deleted.")
	errTooLarge   = httpapi.Fail(http.StatusRequestEntityTooLarge, "The picture is larger than 2 MB.")
	errNoPicture  = httpapi.Fail(http.StatusBadRequest, "Send a PNG, JPEG or GIF picture.")
	errFull       = httpapi.Fail(http.StatusBadRequest, fmt.Sprintf("There are %d pictures already. Delete one first.", maxUploads))
	errOutside    = httpapi.Fail(http.StatusBadRequest, "The square lies outside the picture. Check x, y and size.")
)

// Service answers the avatar operations.
type Service struct {
	DB   *pgxpool.Pool
	Auth *auth.Service
	// making has a place for each upload that is decoded at the same time.
	making chan struct{}
}

// Routes adds the avatar operations.
func (s *Service) Routes(mux *http.ServeMux) {
	s.making = make(chan struct{}, 2)
	const universal = "/rest/api/3/universal_avatar"
	mux.HandleFunc("GET /rest/api/3/avatar/{type}/system", httpapi.Handle(s.system))
	mux.HandleFunc("GET "+universal+"/view/type/{type}", httpapi.Handle(s.viewDefault))
	mux.HandleFunc("GET "+universal+"/view/type/{type}/avatar/{id}", s.Auth.Maybe(s.viewByID))
	mux.HandleFunc("GET "+universal+"/view/type/{type}/owner/{entityId}", s.Auth.Require(s.viewByOwner))
	mux.HandleFunc("GET "+universal+"/type/{type}/owner/{entityId}", s.Auth.Require(s.list))
	mux.HandleFunc("POST "+universal+"/type/{type}/owner/{entityId}", s.Auth.Require(s.store))
	mux.HandleFunc("DELETE "+universal+"/type/{type}/owner/{owningObjectId}/avatar/{id}", s.Auth.Require(s.remove))
	mux.HandleFunc("POST /rest/api/3/issuetype/{id}/avatar2", s.Auth.Require(s.storeForIssueType))
	const project = "/rest/api/3/project/{projectIdOrKey}"
	mux.HandleFunc("GET "+project+"/avatars", s.Auth.Require(s.projectList))
	mux.HandleFunc("POST "+project+"/avatar2", s.Auth.Require(s.projectStore))
	mux.HandleFunc("PUT "+project+"/avatar", s.Auth.Require(s.projectChoose))
	mux.HandleFunc("DELETE "+project+"/avatar/{id}", s.Auth.Require(s.projectRemove))
	mux.HandleFunc("PUT /rest/gidora/1/avatar", s.Auth.Require(s.chooseOwn))
	mux.HandleFunc("GET /rest/gidora/1/avatars", s.Auth.Require(s.ofPeople))
}

// avatar is an avatar in the API's format.
type avatar struct {
	ID             string            `json:"id"`
	Owner          string            `json:"owner,omitempty"`
	IsSystemAvatar bool              `json:"isSystemAvatar"`
	IsSelected     bool              `json:"isSelected"`
	IsDeletable    bool              `json:"isDeletable"`
	FileName       string            `json:"fileName,omitempty"`
	URLs           map[string]string `json:"urls,omitempty"`
}

// systemAvatars returns the fixed drawings of a kind, with selected marked.
func systemAvatars(origin, kindName string, selected int64) []avatar {
	all := pictures.Of(kindName)
	out := make([]avatar, len(all))
	for i, d := range all {
		id := int64(i + 1)
		out[i] = avatar{ID: strconv.FormatInt(id, 10), IsSystemAvatar: true, IsSelected: id == selected,
			FileName: d.Name + ".svg", URLs: pictures.URLs(origin, kindName, id)}
	}
	return out
}

// typeOf returns the kind that r names. Unknown kinds are not found, as the
// universal operations document.
func typeOf(r *http.Request, uploads bool) (string, kind, error) {
	name := r.PathValue("type")
	k, ok := kinds[name]
	if !ok || uploads && !k.upload {
		return "", kind{}, httpapi.Fail(http.StatusNotFound, "There are no avatars of this type.")
	}
	return name, k, nil
}

// system lists the fixed drawings of a type to anyone.
func (s *Service) system(w http.ResponseWriter, r *http.Request) error {
	name := r.PathValue("type")
	if _, ok := kinds[name]; !ok {
		return httpapi.Invalid(map[string]string{"type": "Choose project, issuetype, priority or user."})
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"system": systemAvatars(s.Auth.Origin(r), name, 0)})
	return nil
}

// owner finds the owner of kind k with the ID entity, if viewer sees it, and
// the picture it shows.
func owner(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, k kind, entity, viewer string) (key string, shows int64, err error) {
	err = db.QueryRow(ctx, "SELECT o."+k.key+"::text, o."+k.avatar+" FROM "+k.table+" o WHERE o."+k.key+"::text = $1 AND o."+k.key+
		" IN (SELECT "+k.visible+"($2))", entity, viewer).Scan(&key, &shows)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errNoOwner
	}
	return key, shows, err
}

// list answers the fixed drawings and the uploaded pictures of an owner.
func (s *Service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	name, k, err := typeOf(r, false)
	if err != nil {
		return err
	}
	key, shows, err := owner(r.Context(), s.DB, k, r.PathValue("entityId"), u.AccountID)
	if err != nil {
		return err
	}
	return s.answerList(w, r, name, k, key, shows)
}

func (s *Service) answerList(w http.ResponseWriter, r *http.Request, name string, k kind, key string, shows int64) error {
	origin := s.Auth.Origin(r)
	rows, err := s.DB.Query(r.Context(), "SELECT id FROM avatars WHERE "+k.column+" = $1::text::"+k.cast+" ORDER BY id", key)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	custom := make([]avatar, len(ids))
	for i, id := range ids {
		custom[i] = uploaded(origin, name, key, id, shows)
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"system": systemAvatars(origin, name, shows), "custom": custom})
	return nil
}

func uploaded(origin, name, key string, id, shows int64) avatar {
	return avatar{ID: strconv.FormatInt(id, 10), Owner: key, IsSelected: id == shows, IsDeletable: true, URLs: pictures.URLs(origin, name, id)}
}

// administrator refuses everyone but a server administrator, and keeps that so
// until the change is done.
func administrator(ctx context.Context, tx pgx.Tx, u auth.User) error {
	var admin bool
	if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR SHARE", u.AccountID).Scan(&admin); err != nil {
		return err
	}
	if !access.Administer.Allows(admin, nil) {
		return errAdminsOnly
	}
	return nil
}

// adminChange refuses everyone but a server administrator, and takes the lock
// that changes to the issue types or priorities take.
func adminChange(ctx context.Context, tx pgx.Tx, u auth.User, kindName string) error {
	if err := administrator(ctx, tx, u); err != nil {
		return err
	}
	switch kindName {
	case "issuetype":
		return metadata.LockTypes(ctx, tx, true)
	case "priority":
		return metadata.LockPriorities(ctx, tx, true)
	}
	return nil
}

// store adds an uploaded picture to an owner, for a server administrator.
func (s *Service) store(w http.ResponseWriter, r *http.Request, u auth.User) error {
	name, k, err := typeOf(r, true)
	if err != nil {
		return err
	}
	return s.storeFor(w, r, u, name, k, r.PathValue("entityId"))
}

func (s *Service) storeForIssueType(w http.ResponseWriter, r *http.Request, u auth.User) error {
	return s.storeFor(w, r, u, "issuetype", kinds["issuetype"], r.PathValue("id"))
}

func (s *Service) storeFor(w http.ResponseWriter, r *http.Request, u auth.User, name string, k kind, entity string) error {
	key, _, err := owner(r.Context(), s.DB, k, entity, u.AccountID)
	if err != nil {
		return err
	}
	if !access.Administer.Allows(u.Administrator, nil) {
		return errAdminsOnly
	}
	picture, err := s.receive(w, r)
	if err != nil {
		return err
	}
	return s.keep(w, r, u, name, k, key, picture, func(tx pgx.Tx) error { return adminChange(r.Context(), tx, u, name) })
}

// keep stores picture for the owner key once allowed says yes, and answers it.
func (s *Service) keep(w http.ResponseWriter, r *http.Request, u auth.User, name string, k kind, key string, picture []byte, allowed func(pgx.Tx) error) error {
	var id int64
	err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if err := allowed(tx); err != nil {
			return err
		}
		// allowed locked the owner, so two uploads can't both take the last place.
		var count int
		if err := tx.QueryRow(r.Context(), "SELECT count(*) FROM avatars WHERE "+k.column+" = $1::text::"+k.cast, key).Scan(&count); err != nil {
			return err
		}
		if count >= maxUploads {
			return errFull
		}
		if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
			return err
		}
		return tx.QueryRow(r.Context(), "INSERT INTO avatars ("+k.column+", content, created_by) VALUES ($1::text::"+k.cast+", $2, $3) RETURNING id",
			key, picture, u.AccountID).Scan(&id)
	})
	if pg := (*pgconn.PgError)(nil); errors.As(err, &pg) && pg.Code == "23503" {
		return errNoOwner // it went meanwhile
	}
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, uploaded(s.Auth.Origin(r), name, key, id, 0))
	return nil
}

// receive reads an uploaded picture and cuts the square that x, y and size
// name out of it, as a PNG of 128 by 128 pixels at most.
func (s *Service) receive(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	q := r.URL.Query()
	var at [3]int
	for i, name := range []string{"x", "y", "size"} {
		if !q.Has(name) {
			continue
		}
		n, err := strconv.Atoi(q.Get(name))
		if err != nil || n < 0 {
			return nil, httpapi.Invalid(map[string]string{name: "Send a whole number of pixels that isn't negative."})
		}
		at[i] = n
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUpload))
	if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
		return nil, errTooLarge
	}
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errNoPicture
	}
	select {
	case s.making <- struct{}{}:
		defer func() { <-s.making }()
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
	picture, err := attachments.Square(r.Context(), bytes.NewReader(data), at[0], at[1], at[2], stored)
	switch {
	case errors.Is(err, attachments.ErrNoPicture):
		return nil, errNoPicture
	case errors.Is(err, attachments.ErrOutside):
		return nil, errOutside
	}
	return picture, err
}

// remove deletes an uploaded picture of an owner, for a server administrator.
func (s *Service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	name, k, err := typeOf(r, true)
	if err != nil {
		return err
	}
	key, _, err := owner(r.Context(), s.DB, k, r.PathValue("owningObjectId"), u.AccountID)
	if err != nil {
		return err
	}
	if !access.Administer.Allows(u.Administrator, nil) {
		return errAdminsOnly
	}
	return s.drop(w, r, u, k, key, func(tx pgx.Tx) error { return adminChange(r.Context(), tx, u, name) })
}

// drop deletes the uploaded picture that r names from the owner key, once
// allowed says yes. An owner that showed it shows the first drawing again.
func (s *Service) drop(w http.ResponseWriter, r *http.Request, u auth.User, k kind, key string, allowed func(pgx.Tx) error) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return errNotFound
	}
	if id < pictures.FirstUpload {
		return errFixed
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if err := allowed(tx); err != nil {
			return err
		}
		if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
			return err
		}
		tag, err := tx.Exec(r.Context(), "DELETE FROM avatars WHERE id = $1 AND "+k.column+" = $2::text::"+k.cast, id, key)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNotFound
		}
		_, err = tx.Exec(r.Context(), "UPDATE "+k.table+" SET "+k.avatar+" = $3 WHERE "+k.key+" = $1::text::"+k.cast+" AND "+k.avatar+" = $2",
			key, id, pictures.Fallback)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// project finds the project that r names, if u sees it, and the picture it shows.
func (s *Service) project(r *http.Request, u auth.User) (id int64, shows int64, err error) {
	err = s.DB.QueryRow(r.Context(), `SELECT p.id, p.avatar_id FROM projects p
		WHERE (p.id::text = $1 OR p.id = project_with_key($1)) AND p.id IN (SELECT visible_projects($2))`,
		strings.ToUpper(r.PathValue("projectIdOrKey")), u.AccountID).Scan(&id, &shows)
	if errors.Is(err, pgx.ErrNoRows) {
		err = httpapi.Fail(http.StatusNotFound, "The project was not found.")
	}
	return id, shows, err
}

// manages refuses everyone who may not administer the project, in tx.
func manages(ctx context.Context, tx pgx.Tx, u auth.User, project int64) error {
	_, err := access.Require(ctx, tx, u.AccountID, project, access.AdministerProjects)
	return err
}

func (s *Service) projectList(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, shows, err := s.project(r, u)
	if err != nil {
		return err
	}
	return s.answerList(w, r, "project", kinds["project"], strconv.FormatInt(id, 10), shows)
}

func (s *Service) projectStore(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, _, err := s.project(r, u)
	if err != nil {
		return err
	}
	// Don't read and decode a picture for someone who may not add it.
	allowed := func(tx pgx.Tx) error { return manages(r.Context(), tx, u, id) }
	if err := pgx.BeginFunc(r.Context(), s.DB, allowed); err != nil {
		return err
	}
	picture, err := s.receive(w, r)
	if err != nil {
		return err
	}
	return s.keep(w, r, u, "project", kinds["project"], strconv.FormatInt(id, 10), picture, allowed)
}

func (s *Service) projectRemove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, _, err := s.project(r, u)
	if err != nil {
		return err
	}
	return s.drop(w, r, u, kinds["project"], strconv.FormatInt(id, 10),
		func(tx pgx.Tx) error { return manages(r.Context(), tx, u, id) })
}

// chooseOwn sets the drawing that the signed-in person shows. People choose
// from the fixed drawings only.
func (s *Service) chooseOwn(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[struct {
		ID json.RawMessage `json:"id"`
	}](w, r)
	if err != nil {
		return err
	}
	text := string(in.ID)
	if unquoted, err := strconv.Unquote(text); err == nil {
		text = unquoted
	}
	id, err := strconv.ParseInt(text, 10, 64)
	if count := int64(len(pictures.Of("user"))); err != nil || id < 1 || id > count {
		return httpapi.Invalid(map[string]string{"id": fmt.Sprintf("Choose a drawing from 1 to %d.", count)})
	}
	if _, err := s.DB.Exec(r.Context(), "UPDATE users SET avatar_id = $2 WHERE account_id = $1", u.AccountID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ofPeople answers the drawings of the people that r names, for the web app.
// It leaves out those who haven't chosen one and those the viewer doesn't see,
// so that nobody learns which of the two it is.
func (s *Service) ofPeople(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ids := r.URL.Query()["accountId"]
	if len(ids) < 1 || len(ids) > maxPeople {
		return httpapi.Invalid(map[string]string{"accountId": fmt.Sprintf("Name 1 to %d people.", maxPeople)})
	}
	rows, err := s.DB.Query(r.Context(), `SELECT account_id, avatar_id::integer FROM users
		WHERE account_id = ANY($1) AND avatar_id <> $2 AND account_id IN (SELECT visible_users($3)) ORDER BY account_id`,
		ids, pictures.Fallback, u.AccountID)
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (a api.PersonAvatar, err error) {
		err = row.Scan(&a.AccountId, &a.AvatarId)
		return
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, found)
	return nil
}

// projectChoose makes a fixed drawing or one of the project's own pictures the
// one it shows.
func (s *Service) projectChoose(w http.ResponseWriter, r *http.Request, u auth.User) error {
	project, _, err := s.project(r, u)
	if err != nil {
		return err
	}
	in, err := httpapi.Read[struct {
		ID json.RawMessage `json:"id"`
	}](w, r)
	if err != nil {
		return err
	}
	text := string(in.ID)
	if unquoted, err := strconv.Unquote(text); err == nil {
		text = unquoted
	}
	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return httpapi.Invalid(map[string]string{"id": "Send the ID of an avatar."})
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if err := manages(r.Context(), tx, u, project); err != nil {
			return err
		}
		ok, err := pictures.Mine(r.Context(), tx, "project", strconv.FormatInt(project, 10), id)
		if err != nil {
			return err
		}
		if !ok {
			return errNotFound
		}
		if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
			return err
		}
		_, err = tx.Exec(r.Context(), "UPDATE projects SET avatar_id = $2 WHERE id = $1", project, id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// wanted reads the size and format that r asks for. A missing size is 128
// pixels; format names no difference, but an unknown one is refused.
func wanted(r *http.Request) (side int, err error) {
	q := r.URL.Query()
	if f := q.Get("format"); f != "" && f != "png" && f != "svg" {
		return 0, httpapi.Invalid(map[string]string{"format": "Choose png or svg."})
	}
	if !q.Has("size") {
		return stored, nil
	}
	side, ok := pictures.Sizes[q.Get("size")]
	if !ok {
		return 0, httpapi.Invalid(map[string]string{"size": "Choose xsmall, small, medium, large or xlarge."})
	}
	return side, nil
}

// viewDefault shows the first drawing of a kind to anyone.
func (s *Service) viewDefault(w http.ResponseWriter, r *http.Request) error {
	name, _, err := typeOf(r, false)
	if err != nil {
		return err
	}
	side, err := wanted(r)
	if err != nil {
		return err
	}
	return showDrawing(w, r, name, pictures.Fallback, side, fixed)
}

// viewByID shows a fixed drawing to anyone, and an uploaded picture to those
// who see its owner.
func (s *Service) viewByID(w http.ResponseWriter, r *http.Request, u auth.User, _ bool) error {
	name, k, err := typeOf(r, false)
	if err != nil {
		return err
	}
	side, err := wanted(r)
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return errNotFound
	}
	return s.show(w, r, name, k, id, side, u.AccountID, fixed)
}

// viewByOwner shows the picture of an owner to those who see it.
func (s *Service) viewByOwner(w http.ResponseWriter, r *http.Request, u auth.User) error {
	name, k, err := typeOf(r, false)
	if err != nil {
		return err
	}
	side, err := wanted(r)
	if err != nil {
		return err
	}
	_, shows, err := owner(r.Context(), s.DB, k, r.PathValue("entityId"), u.AccountID)
	if errors.Is(err, errNoOwner) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	// The owner may choose another picture at any time, so the browser asks again.
	return s.show(w, r, name, k, shows, side, u.AccountID, private)
}

func (s *Service) show(w http.ResponseWriter, r *http.Request, name string, k kind, id int64, side int, viewer, drawingCache string) error {
	if id < pictures.FirstUpload {
		return showDrawing(w, r, name, id, side, drawingCache)
	}
	var content []byte
	var created time.Time
	err := s.DB.QueryRow(r.Context(), "SELECT a.content, a.created_at FROM avatars a WHERE a.id = $1 AND a."+k.column+
		" IN (SELECT "+k.visible+"($2))", id, viewer).Scan(&content, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	if side != stored {
		if content, err = attachments.Square(r.Context(), bytes.NewReader(content), 0, 0, 0, side); err != nil {
			return err
		}
	}
	careful(w.Header(), "image/png", private, strconv.FormatInt(id, 10)+"-"+strconv.Itoa(side))
	http.ServeContent(w, r, "", created, bytes.NewReader(content))
	return nil
}

// The caches of pictures: a fixed drawing by its number changes only with a
// new version of Gidora; anything else is asked for again each time.
const (
	fixed   = "public, max-age=3600"
	private = "private, no-cache"
)

// showDrawing serves a fixed drawing as SVG, cached as cache says.
func showDrawing(w http.ResponseWriter, r *http.Request, name string, id int64, side int, cache string) error {
	data, ok := pictures.SVG(name, id, side)
	if !ok {
		return errNotFound
	}
	// A new version of Gidora can draw it differently, so the content is its version.
	careful(w.Header(), "image/svg+xml", cache, fmt.Sprintf("%x", sha256.Sum256(data)))
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	return nil
}

// careful sets the headers of a picture, as for attachments: an uploaded one
// came from someone, and SVG could run scripts if it were opened on its own.
func careful(h http.Header, contentType, cache, version string) {
	h.Set("Content-Type", contentType)
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", cache)
	h.Set("ETag", `"`+version+`"`)
}

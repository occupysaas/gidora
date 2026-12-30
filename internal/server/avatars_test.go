package server

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const (
	demoProject = "/rest/api/3/project/DEMO"
	viewAvatar  = "/rest/api/3/universal_avatar/view/type/"
	ownerAvatar = "/rest/api/3/universal_avatar/type/"
)

// picture asks for an avatar's picture and returns the answer and its body.
func (c *client) picture(path string) (*http.Response, []byte) {
	t := c.site.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", c.site.url+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, data
}

// side reads the width and height of a PNG.
func side(t *testing.T, data []byte) (int, int) {
	t.Helper()
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return config.Width, config.Height
}

func encodedAs(t *testing.T, write func(io.Writer, image.Image) error, w, h int) string {
	t.Helper()
	picture := image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{color.Black, color.White})
	var out bytes.Buffer
	if err := write(&out, picture); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestSystemAvatars(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	anyone := s.anonymous()
	for kind, count := range map[string]int{"project": 13, "issuetype": 13, "user": 13, "priority": 6} {
		got := anyone.want(200, "GET", "/rest/api/3/avatar/"+kind+"/system", "")
		list := got.at("system").([]any)
		equal(t, kind+" drawings", len(list), count)
		equal(t, kind+" id", got.at("system", 0, "id"), "1")
		equal(t, kind+" system", got.at("system", 0, "isSystemAvatar"), true)
		equal(t, kind+" deletable", got.at("system", 0, "isDeletable"), false)
		equal(t, kind+" small", got.at("system", 1, "urls", "16x16"), s.url+viewAvatar+kind+"/avatar/2?size=xsmall")
		equal(t, kind+" large", got.at("system", 1, "urls", "48x48"), s.url+viewAvatar+kind+"/avatar/2?size=large")
	}
	equal(t, "file", anyone.want(200, "GET", "/rest/api/3/avatar/project/system", "").at("system", 1, "fileName"), "bug.svg")
	anyone.want(400, "GET", "/rest/api/3/avatar/board/system", "")

	for path, width := range map[string]string{
		viewAvatar + "project":                                 `width="128"`,
		viewAvatar + "project?size=xsmall":                     `width="16"`,
		viewAvatar + "issuetype/avatar/13":                     `width="128"`,
		viewAvatar + "priority/avatar/6?size=large&format=png": `width="48"`,
		viewAvatar + "user/avatar/2?size=small":                `width="24"`,
	} {
		res, data := anyone.picture(path)
		equal(t, path, res.StatusCode, 200)
		equal(t, path+" type", res.Header.Get("Content-Type"), "image/svg+xml")
		equal(t, path+" sandbox", strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox"), true)
		equal(t, path+" sniff", res.Header.Get("X-Content-Type-Options"), "nosniff")
		equal(t, path+" svg", strings.HasPrefix(string(data), "<svg ") && strings.Contains(string(data), width), true)
		equal(t, path+" script", strings.Contains(string(data), "script"), false)
	}
	for path, status := range map[string]int{
		viewAvatar + "project?size=huge":    400,
		viewAvatar + "project?size=128":     400,
		viewAvatar + "project?format=gif":   400,
		viewAvatar + "board":                404,
		viewAvatar + "project/avatar/14":    404,
		viewAvatar + "project/avatar/0":     404,
		viewAvatar + "priority/avatar/7":    404,
		viewAvatar + "project/avatar/x":     404,
		viewAvatar + "project/avatar/10000": 404,
		ownerAvatar + "project/owner/10000": 401,
		viewAvatar + "project/owner/10000":  401,
	} {
		res, _ := anyone.picture(path)
		equal(t, path, res.StatusCode, status)
	}
}

func TestProjectAvatars(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	project := ada.want(200, "GET", demoProject, "").at("id").(string)

	list := mei.want(200, "GET", demoProject+"/avatars", "")
	equal(t, "drawings", len(list.at("system").([]any)), 13)
	equal(t, "own", len(list.at("custom").([]any)), 0)
	equal(t, "first drawing", list.at("system", 0, "isSelected"), true)
	equal(t, "second drawing", list.at("system", 1, "isSelected"), false)
	noam.want(404, "GET", demoProject+"/avatars", "")

	// Only who manages the project adds pictures.
	upload := pngFile(t, 300, 200)
	mei.want(403, "POST", demoProject+"/avatar2", upload)
	noam.want(404, "POST", demoProject+"/avatar2", upload)
	mei.want(403, "POST", demoProject+"/avatar2", "not a picture") // refused before it is read
	created := ada.want(201, "POST", demoProject+"/avatar2?x=10&y=20&size=150", upload)
	id := created.at("id").(string)
	equal(t, "system", created.at("isSystemAvatar"), false)
	equal(t, "deletable", created.at("isDeletable"), true)
	equal(t, "selected", created.at("isSelected"), false)
	equal(t, "owner", created.at("owner"), project)
	equal(t, "kept", s.count("SELECT count(*) FROM avatars WHERE project_id = "+project), 1)
	equal(t, "logged", s.count("SELECT count(*) FROM audit_entries WHERE object_type = 'avatars' AND object_id = '"+id+"'"), 1)

	// It is kept as a PNG of 128 by 128, and served smaller on request.
	res, data := mei.picture(viewAvatar + "project/avatar/" + id)
	equal(t, "status", res.StatusCode, 200)
	equal(t, "type", res.Header.Get("Content-Type"), "image/png")
	equal(t, "private", res.Header.Get("Cache-Control"), "private, no-cache")
	w, h := side(t, data)
	equal(t, "width", w, 128)
	equal(t, "height", h, 128)
	res, data = mei.picture(viewAvatar + "project/avatar/" + id + "?size=xsmall&format=svg")
	equal(t, "small status", res.StatusCode, 200)
	equal(t, "small type", res.Header.Get("Content-Type"), "image/png")
	w, _ = side(t, data)
	equal(t, "small width", w, 16)
	// Who can't see the project can't see its picture.
	res, _ = noam.picture(viewAvatar + "project/avatar/" + id)
	equal(t, "hidden", res.StatusCode, 404)
	res, _ = s.anonymous().picture(viewAvatar + "project/avatar/" + id)
	equal(t, "anonymous", res.StatusCode, 404)
	res, _ = mei.picture(viewAvatar + "issuetype/avatar/" + id)
	equal(t, "other type", res.StatusCode, 404)

	// Choosing.
	mei.want(403, "PUT", demoProject+"/avatar", `{"id":"2"}`)
	ada.want(404, "PUT", demoProject+"/avatar", `{"id":"14"}`)
	ada.want(404, "PUT", demoProject+"/avatar", `{"id":"99999"}`)
	ada.want(400, "PUT", demoProject+"/avatar", `{"id":"two"}`)
	ada.want(204, "PUT", demoProject+"/avatar", `{"id":3}`)
	equal(t, "drawing chosen", mei.want(200, "GET", demoProject+"/avatars", "").at("system", 2, "isSelected"), true)
	ada.want(204, "PUT", demoProject+"/avatar", `{"id":"`+id+`"}`)
	list = mei.want(200, "GET", ownerAvatar+"project/owner/"+project, "")
	equal(t, "own chosen", list.at("custom", 0, "isSelected"), true)
	equal(t, "drawing left", list.at("system", 2, "isSelected"), false)
	res, data = mei.picture(viewAvatar + "project/owner/" + project + "?size=medium")
	equal(t, "by owner", res.StatusCode, 200)
	w, _ = side(t, data)
	equal(t, "by owner width", w, 32)
	res, _ = noam.picture(viewAvatar + "project/owner/" + project)
	equal(t, "owner hidden", res.StatusCode, 404)
	res, _ = s.anonymous().picture(viewAvatar + "project/owner/" + project)
	equal(t, "owner for a stranger", res.StatusCode, 401)

	// Deleting the picture the project shows brings back the first drawing.
	ada.want(400, "DELETE", demoProject+"/avatar/1", "")
	mei.want(403, "DELETE", demoProject+"/avatar/"+id, "")
	ada.want(204, "DELETE", demoProject+"/avatar/"+id, "")
	ada.want(404, "DELETE", demoProject+"/avatar/"+id, "")
	equal(t, "fallback", s.count("SELECT avatar_id FROM projects WHERE key = 'DEMO'"), 1)
	equal(t, "gone", s.count("SELECT count(*) FROM avatars"), 0)
}

func TestNoAvatar(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	const add = demoProject + "/avatar2"
	for name, body := range map[string]string{
		"text":  "not a picture",
		"empty": "",
		"svg":   `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		"webp":  "RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00\x2f\x00\x00\x00\x10\x07\x10\x11\x11\x88\x88\xfe\x07\x00",
		"cut":   pngFile(t, 300, 200)[:60],
	} {
		got := ada.want(400, "POST", add, body)
		equal(t, name, got.at("errorMessages", 0), "Send a PNG, JPEG or GIF picture.")
	}
	ada.want(400, "POST", add+"?x=200&size=150", pngFile(t, 300, 200))
	ada.want(400, "POST", add+"?y=1", pngFile(t, 300, 200))
	ada.want(400, "POST", add+"?x=-1", pngFile(t, 300, 200))
	ada.want(400, "POST", add+"?size=big", pngFile(t, 300, 200))
	ada.want(413, "POST", add, strings.Repeat("a", 2<<20+1))
	equal(t, "nothing kept", s.count("SELECT count(*) FROM avatars"), 0)

	// JPEG and GIF are read, and kept as PNG.
	for name, body := range map[string]string{
		"jpeg": encodedAs(t, func(w io.Writer, m image.Image) error { return jpeg.Encode(w, m, nil) }, 40, 60),
		"gif":  encodedAs(t, func(w io.Writer, m image.Image) error { return gif.Encode(w, m, nil) }, 60, 40),
	} {
		id := ada.want(201, "POST", add, body).at("id").(string)
		res, data := ada.picture(viewAvatar + "project/avatar/" + id)
		equal(t, name, res.Header.Get("Content-Type"), "image/png")
		// Smaller pictures aren't made larger.
		w, h := side(t, data)
		equal(t, name+" width", w, 40)
		equal(t, name+" height", h, 40)
	}
}

func TestOtherAvatars(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	upload := pngFile(t, 64, 64)

	// Issue types and priorities get pictures from server administrators.
	mei.want(403, "POST", "/rest/api/3/issuetype/1/avatar2", upload)
	ada.want(404, "POST", "/rest/api/3/issuetype/999/avatar2", upload)
	task := ada.want(201, "POST", "/rest/api/3/issuetype/1/avatar2?size=64", upload).at("id").(string)
	equal(t, "type owner", s.count("SELECT issue_type_id FROM avatars WHERE id = "+task), 1)
	mei.want(403, "POST", ownerAvatar+"priority/owner/1", upload)
	priority := ada.want(201, "POST", ownerAvatar+"priority/owner/1", upload).at("id").(string)
	ada.want(404, "POST", ownerAvatar+"user/owner/"+s.mei, upload)
	ada.want(404, "POST", ownerAvatar+"board/owner/1", upload)

	list := mei.want(200, "GET", ownerAvatar+"issuetype/owner/1", "")
	equal(t, "type pictures", list.at("custom", 0, "id"), task)
	equal(t, "type drawings", len(list.at("system").([]any)), 13)
	equal(t, "priority drawings", len(mei.want(200, "GET", ownerAvatar+"priority/owner/1", "").at("system").([]any)), 6)
	equal(t, "own drawing", mei.want(200, "GET", ownerAvatar+"user/owner/"+s.mei, "").at("system", 0, "isSelected"), true)
	// A drawing by its number may be kept an hour; by its owner it is asked for
	// again, because the owner can choose another at any time.
	res, _ := mei.picture(viewAvatar + "user/avatar/1")
	equal(t, "drawing cached", res.Header.Get("Cache-Control"), "public, max-age=3600")
	res, _ = mei.picture(viewAvatar + "user/owner/" + s.mei)
	equal(t, "owner drawing", res.Header.Get("Content-Type"), "image/svg+xml")
	equal(t, "owner drawing asked again", res.Header.Get("Cache-Control"), "private, no-cache")

	// Mei browses a project with Task; Noam browses none.
	res, _ = mei.picture(viewAvatar + "issuetype/avatar/" + task)
	equal(t, "type seen", res.StatusCode, 200)
	res, _ = noam.picture(viewAvatar + "issuetype/avatar/" + task)
	equal(t, "type hidden", res.StatusCode, 404)
	res, _ = noam.picture(viewAvatar + "issuetype/avatar/1")
	equal(t, "drawing for all", res.StatusCode, 200)

	// An owner shows a drawing of its kind or one of its own pictures.
	const typePath, priorityPath = "/rest/api/3/issuetype/", "/rest/api/3/priority/"
	mei.want(403, "PUT", typePath+"1", `{"avatarId":`+task+`}`)
	ada.want(400, "PUT", typePath+"2", `{"avatarId":`+task+`}`)
	ada.want(400, "PUT", typePath+"1", `{"avatarId":`+priority+`}`)
	ada.want(400, "PUT", typePath+"1", `{"avatarId":9999}`)
	chosen := ada.want(200, "PUT", typePath+"1", `{"avatarId":`+task+`}`)
	equal(t, "type chosen", chosen.at("avatarId"), float64(s.count("SELECT "+task)))
	equal(t, "type shows", s.count("SELECT avatar_id FROM issue_types WHERE id = 1"), s.count("SELECT "+task))
	ada.want(400, "PUT", priorityPath+"2", `{"avatarId":`+priority+`}`)
	ada.want(400, "PUT", priorityPath+"1", `{"avatarId":`+task+`}`)
	ada.want(400, "POST", strings.TrimSuffix(priorityPath, "/"), `{"name":"Own","statusColor":"#123","avatarId":`+priority+`}`)
	ada.want(204, "PUT", priorityPath+"1", `{"avatarId":`+priority+`}`)
	equal(t, "priority shows", s.count("SELECT icon FROM priorities WHERE id = 1"), s.count("SELECT "+priority))
	equal(t, "other priority", s.count("SELECT icon FROM priorities WHERE id = 2") < 10000, true)

	// Deleting: administrators only, never a drawing, only from its owner.
	ada.want(400, "DELETE", ownerAvatar+"priority/owner/1/avatar/2", "")
	mei.want(403, "DELETE", ownerAvatar+"priority/owner/1/avatar/"+priority, "")
	ada.want(404, "DELETE", ownerAvatar+"priority/owner/2/avatar/"+priority, "")
	ada.want(404, "DELETE", ownerAvatar+"issuetype/owner/1/avatar/"+priority, "")
	ada.want(204, "DELETE", ownerAvatar+"priority/owner/1/avatar/"+priority, "")
	equal(t, "priority fallback", s.count("SELECT icon FROM priorities WHERE id = 1"), 1)
	ada.want(204, "DELETE", ownerAvatar+"issuetype/owner/1/avatar/"+task, "")
	equal(t, "type fallback", s.count("SELECT avatar_id FROM issue_types WHERE id = 1"), 1)
	equal(t, "gone", s.count("SELECT count(*) FROM avatars"), 0)
}

func TestPersonAvatar(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	const own = "/rest/gidora/1/avatar"
	s.anonymous().want(401, "PUT", own, `{"id":2}`)
	for _, body := range []string{`{"id":0}`, `{"id":14}`, `{"id":"two"}`, `{"id":10000}`, `{}`} {
		mei.want(400, "PUT", own, body)
	}
	equal(t, "first drawing", s.count("SELECT avatar_id FROM users WHERE account_id = '"+s.mei+"'"), 1)

	// The links name the person, so they show what is chosen later too.
	links := mei.want(200, "GET", "/rest/api/3/myself", "")
	equal(t, "own link", links.at("avatarUrls", "48x48"), s.url+viewAvatar+"user/owner/"+url.PathEscape(s.mei)+"?size=large")
	equal(t, "seen by others", ada.want(200, "GET", "/rest/api/3/user?accountId="+url.QueryEscape(s.mei), "").at("avatarUrls", "16x16"),
		s.url+viewAvatar+"user/owner/"+url.PathEscape(s.mei)+"?size=xsmall")

	mei.want(204, "PUT", own, `{"id":"5"}`)
	equal(t, "chosen", s.count("SELECT avatar_id FROM users WHERE account_id = '"+s.mei+"'"), 5)
	equal(t, "listed", ada.want(200, "GET", ownerAvatar+"user/owner/"+s.mei, "").at("system", 4, "isSelected"), true)
	res, data := ada.picture(viewAvatar + "user/owner/" + url.PathEscape(s.mei) + "?size=large")
	equal(t, "shown", res.StatusCode, 200)
	equal(t, "drawing", res.Header.Get("Content-Type"), "image/svg+xml")
	equal(t, "size", strings.Contains(string(data), `width="48"`), true)
	equal(t, "Ada unchanged", s.count("SELECT avatar_id FROM users WHERE account_id = '"+s.ada+"'"), 1)
}

func TestPeoplesAvatars(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	const people = "/rest/gidora/1/avatars"
	ask := people + "?accountId=" + url.QueryEscape(s.mei) + "&accountId=" + url.QueryEscape(s.ada) + "&accountId=nobody"
	s.anonymous().want(401, "GET", ask, "")
	mei.want(400, "GET", people, "")
	mei.want(400, "GET", people+"?"+strings.Repeat("accountId=x&", 101), "")
	equal(t, "nobody chose", len(ada.want(200, "GET", ask, "").body.([]any)), 0)
	mei.want(204, "PUT", "/rest/gidora/1/avatar", `{"id":5}`)
	got := ada.want(200, "GET", ask, "")
	equal(t, "one chose", len(got.body.([]any)), 1)
	equal(t, "who", got.at(0, "accountId"), s.mei)
	equal(t, "which", got.at(0, "avatarId"), float64(5))
	// The answer agrees with the picture itself about whom the viewer sees.
	res, _ := noam.picture(viewAvatar + "user/owner/" + url.PathEscape(s.mei))
	equal(t, "same rule", len(noam.want(200, "GET", ask, "").body.([]any)) == 1, res.StatusCode == 200)
}

func TestAvatarLimit(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	upload := pngFile(t, 16, 16)
	for _, c := range []struct{ add, list, column, owner string }{
		{demoProject + "/avatar2", demoProject + "/avatars", "project_id", "(SELECT id FROM projects WHERE key = 'DEMO')"},
		{"/rest/api/3/issuetype/1/avatar2", ownerAvatar + "issuetype/owner/1", "issue_type_id", "1"},
		{ownerAvatar + "priority/owner/1", ownerAvatar + "priority/owner/1", "priority_id", "1"},
	} {
		s.exec("INSERT INTO avatars (" + c.column + ", content) SELECT " + c.owner + ", '' FROM generate_series(1, 19)")
		// Only one of two at the same time gets the last place.
		answers := make(chan int, 2)
		for range 2 {
			go func() {
				status, _ := ada.send("POST", c.add, upload)
				answers <- status
			}()
		}
		a, b := <-answers, <-answers
		equal(t, c.column+" together", a+b, 201+400)
		equal(t, c.column+" kept", len(ada.want(200, "GET", c.list, "").at("custom").([]any)), 20)
		ada.want(400, "POST", c.add, upload)
		s.exec("DELETE FROM avatars WHERE id = (SELECT min(id) FROM avatars WHERE " + c.column + " IS NOT NULL)")
		ada.want(201, "POST", c.add, upload)
	}
}

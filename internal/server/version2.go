package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
)

// version2 adds the version 2 operations that jira-cli can't do without, and
// no others. Each one runs its version 3 twin, which checks who may do it. In
// version 2 rich text is a string.
func version2(mux *http.ServeMux) {
	const issue = "/rest/api/2/issue/{issueIdOrKey}"
	for _, pattern := range []string{
		"GET /rest/api/2/serverInfo", "GET /rest/api/2/myself", "GET /rest/api/2/field",
		"POST /rest/api/2/issue", "GET " + issue, "PUT " + issue, "DELETE " + issue,
		"POST " + issue + "/comment", "POST " + issue + "/transitions", "POST " + issue + "/worklog",
		"GET /rest/api/2/issueLinkType", "POST /rest/api/2/issueLink", "DELETE /rest/api/2/issueLink/{linkId}",
	} {
		mux.HandleFunc(pattern, httpapi.Handle(func(w http.ResponseWriter, r *http.Request) error {
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
			if err != nil {
				return httpapi.Fail(http.StatusRequestEntityTooLarge, "The request body is too large.")
			}
			twin := r.Clone(r.Context())
			twin.Body = io.NopCloser(bytes.NewReader(fromVersion2(body)))
			twin.URL, err = url.Parse(strings.Replace(r.URL.RequestURI(), "/rest/api/2/", "/rest/api/3/", 1))
			if err != nil {
				return err
			}
			mux.ServeHTTP(w, twin)
			return nil
		}))
	}
}

// fromVersion2 rewrites a request body for version 3. What it doesn't
// understand stays as it is, for version 3 to refuse.
func fromVersion2(body []byte) []byte {
	var in map[string]json.RawMessage
	if json.Unmarshal(body, &in) != nil || in == nil {
		return body
	}
	richText(in, "body")
	richText(in, "comment")
	if publicOnly(in["properties"]) {
		delete(in, "properties")
	}
	var comment map[string]json.RawMessage
	if json.Unmarshal(in["comment"], &comment) == nil && comment != nil {
		richText(comment, "body")
		in["comment"], _ = json.Marshal(comment)
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(in["fields"], &fields) == nil && fields != nil {
		richText(fields, "description")
		// jira-cli sends an empty parent with every edit.
		if string(fields["parent"]) == "{}" {
			delete(fields, "parent")
		}
		in["fields"], _ = json.Marshal(fields)
	}
	var update map[string]json.RawMessage
	if json.Unmarshal(in["update"], &update) == nil && update != nil {
		rewrite := func(field string, change func(operation map[string]json.RawMessage)) {
			var operations []map[string]json.RawMessage
			if json.Unmarshal(update[field], &operations) != nil {
				return
			}
			for _, operation := range operations {
				change(operation)
			}
			update[field], _ = json.Marshal(operations)
		}
		rewrite("description", func(operation map[string]json.RawMessage) { richText(operation, "set") })
		rewrite("comment", func(operation map[string]json.RawMessage) {
			var comment map[string]json.RawMessage
			if json.Unmarshal(operation["add"], &comment) == nil && comment != nil {
				richText(comment, "body")
				operation["add"], _ = json.Marshal(comment)
			}
		})
		in["update"], _ = json.Marshal(update)
	}
	out, _ := json.Marshal(in)
	return out
}

// publicOnly reports whether the only property says that a comment is for
// everyone, which jira-cli sends with every comment. An internal one must not
// lose that mark, so it is refused.
func publicOnly(raw json.RawMessage) bool {
	var properties []struct {
		Key   string `json:"key"`
		Value struct {
			Internal *bool `json:"internal"`
		} `json:"value"`
	}
	if json.Unmarshal(raw, &properties) != nil || len(properties) != 1 {
		return false
	}
	p := properties[0]
	return p.Key == "sd.public.comment" && p.Value.Internal != nil && !*p.Value.Internal
}

// richText turns a string into a document, and a blank one into null.
func richText(in map[string]json.RawMessage, name string) {
	var text *string
	if json.Unmarshal(in[name], &text) != nil || text == nil {
		return
	}
	in[name] = issues.PlainDocument(*text)
}

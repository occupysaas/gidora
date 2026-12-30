// Package devinfo stores development data sent by registered programs.
package devinfo

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

var missing = httpapi.Fail(404, "Development information not found.")
var invalid = httpapi.Fail(400, "Check the development information and its limits.")

func Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET /rest/gidora/1/issue/{issueIdOrKey}/development", accounts.Require(summary(accounts.DB)))
	for pattern, kind := range map[string]string{
		"POST /rest/devinfo/0.10/bulk":                                                "devinfo",
		"GET /rest/devinfo/0.10/repository/{repositoryId}":                            "devinfo",
		"DELETE /rest/devinfo/0.10/repository/{repositoryId}":                         "devinfo",
		"DELETE /rest/devinfo/0.10/bulkByProperties":                                  "devinfo",
		"GET /rest/devinfo/0.10/existsByProperties":                                   "devinfo",
		"DELETE /rest/devinfo/0.10/repository/{repositoryId}/{entityType}/{entityId}": "devinfo",
		"POST /rest/deployments/0.1/bulk":                                             "deployments",
		"DELETE /rest/deployments/0.1/bulkByProperties":                               "deployments",
		"GET /rest/deployments/0.1/pipelines/{pipelineId}/environments/{environmentId}/deployments/{deploymentSequenceNumber}":               "deployments",
		"DELETE /rest/deployments/0.1/pipelines/{pipelineId}/environments/{environmentId}/deployments/{deploymentSequenceNumber}":            "deployments",
		"GET /rest/deployments/0.1/pipelines/{pipelineId}/environments/{environmentId}/deployments/{deploymentSequenceNumber}/gating-status": "deployments",
		"POST /rest/builds/0.1/bulk":                                          "builds",
		"DELETE /rest/builds/0.1/bulkByProperties":                            "builds",
		"GET /rest/builds/0.1/pipelines/{pipelineId}/builds/{buildNumber}":    "builds",
		"DELETE /rest/builds/0.1/pipelines/{pipelineId}/builds/{buildNumber}": "builds",
	} {
		mux.HandleFunc(pattern, accounts.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			if u.Program == "" {
				return httpapi.Fail(403, "Use a program with permission to send development information.")
			}
			ctx := r.Context()
			var answer any
			var batch submission
			var err error
			if r.Method == "POST" {
				batch, err = read(w, r, kind)
				if err != nil {
					return err
				}
			}
			err = pgx.BeginFunc(ctx, accounts.DB, func(tx pgx.Tx) error {
				if r.Method == "DELETE" {
					if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
						return err
					}
				}
				// The grant might have ended while we were reading the body.
				if err := u.LockProgram(ctx, tx, "send:gidora-development"); err != nil {
					return err
				}
				if r.Method == "POST" {
					answer = batch.answer
					return batch.save(ctx, tx, u)
				}
				answer, err = lookup(r, tx, u.Program, kind)
				return err
			})
			if err != nil {
				return err
			}
			switch r.Method {
			case "DELETE":
				w.WriteHeader(202)
			case "POST":
				httpapi.JSON(w, 202, answer)
			default:
				httpapi.JSON(w, 200, answer)
			}
			return nil
		}))
	}
}

func lookup(r *http.Request, tx pgx.Tx, client, kind string) (any, error) {
	ctx := r.Context()
	for _, name := range []string{"pipelineId", "environmentId", "repositoryId", "entityId"} {
		v := r.PathValue(name)
		if !utf8.ValidString(v) || strings.ContainsRune(v, 0) || len(v) > 1024 {
			return nil, invalid
		}
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, invalid
	}
	param := "_updateSequenceNumber"
	if kind == "devinfo" {
		param = "_updateSequenceId"
	}
	maxVersion := int64(math.MaxInt64)
	if query.Has(param) {
		maxVersion, err = strconv.ParseInt(query.Get(param), 10, 64)
		if err != nil || len(query[param]) != 1 || maxVersion < 0 {
			return nil, invalid
		}
		query.Del(param)
	}
	repo := r.PathValue("repositoryId")
	byProperty := strings.HasSuffix(r.Pattern, "ByProperties")
	properties := map[string]string{}
	if byProperty {
		for key, values := range query {
			if len(values) != 1 {
				return nil, invalid
			}
			properties[key] = values[0]
		}
		if len(properties) == 0 {
			return nil, invalid
		}
	} else if len(query) > 0 {
		return nil, invalid
	}
	tags, err := hashProperties(properties)
	if err != nil {
		return nil, err
	}
	if byProperty && r.Method == "GET" {
		var exists bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM development WHERE client=$1 AND kind='repositories' AND properties @> $2 AND version<=$3)`, client, tags, maxVersion).Scan(&exists)
		return map[string]bool{"hasDataMatchingProperties": exists}, err
	}
	var count int64
	switch {
	case kind == "devinfo" && r.Method == "GET":
		return repository(ctx, tx, client, repo)
	case kind == "devinfo" && r.PathValue("entityType") != "":
		child := map[string]string{"commit": "commits", "branch": "branches", "pull_request": "pullRequests"}[r.PathValue("entityType")]
		if child == "" {
			return nil, invalid
		}
		_, err = tx.Exec(ctx, `DELETE FROM development WHERE client=$1 AND repository=$2 AND kind=$3 AND entity=$4 AND version<=$5`, client, repo, child, r.PathValue("entityId"), maxVersion)
		return nil, err
	case kind == "devinfo":
		// A newer child still needs its repository.
		deleted, e := tx.Exec(ctx, `DELETE FROM development d WHERE client=$1 AND repository<>'' AND version<=$4
 AND ($2='' OR repository=$2) AND (kind<>'repositories' OR NOT EXISTS (
 SELECT FROM development newer WHERE newer.client=d.client AND newer.repository=d.repository AND newer.version>$4))
 AND EXISTS (SELECT FROM development parent WHERE parent.client=d.client AND parent.repository=d.repository
 AND parent.kind='repositories' AND parent.properties @> $3)`, client, repo, tags, maxVersion)
		count, err = deleted.RowsAffected(), e
	case byProperty:
		deleted, e := tx.Exec(ctx, `DELETE FROM development WHERE client=$1 AND kind=$2 AND properties @> $3 AND version<=$4`, client, kind, tags, maxVersion)
		count, err = deleted.RowsAffected(), e
	default:
		return run(r, tx, client, kind, maxVersion)
	}
	if err == nil && count > 0 {
		_, err = tx.Exec(ctx, `SELECT append_audit('settings','development','DELETE',jsonb_build_object('id',$1::text),NULL,'{}',NULL)`, client)
	}
	return nil, err
}

func run(r *http.Request, tx pgx.Tx, client, kind string, limit int64) (any, error) {
	number := "buildNumber"
	if kind == "deployments" {
		number = "deploymentSequenceNumber"
	}
	n, err := strconv.ParseInt(r.PathValue(number), 10, 64)
	if err != nil || n < 0 {
		return nil, invalid
	}
	pipeline, environment := r.PathValue("pipelineId"), r.PathValue("environmentId")
	args := []any{client, kind, pipeline, environment, n}
	const match = " FROM development WHERE client=$1 AND kind=$2 AND entity=$3 AND environment=$4 AND run=$5"
	if r.Method == "DELETE" {
		_, err = tx.Exec(r.Context(), "DELETE"+match+" AND version<=$6", append(args, limit)...)
		return nil, err
	}
	var data []byte
	err = tx.QueryRow(r.Context(), "SELECT data"+match, args...).Scan(&data)
	if err == pgx.ErrNoRows {
		return nil, missing
	}
	if strings.HasSuffix(r.Pattern, "/gating-status") {
		return object{"pipelineId": pipeline, "environmentId": environment, number: n, "gatingStatus": "allowed", "details": []any{}}, err
	}
	return json.RawMessage(data), err
}

func repository(ctx context.Context, tx pgx.Tx, client, repo string) (any, error) {
	rows, err := tx.Query(ctx, `SELECT kind,data FROM development WHERE client=$1 AND repository=$2 AND repository<>''
 ORDER BY (kind='repositories') DESC,updated DESC,id DESC LIMIT 401`, client, repo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result map[string]json.RawMessage
	children := map[string][]json.RawMessage{}
	for rows.Next() {
		var kind string
		var data json.RawMessage
		if err = rows.Scan(&kind, &data); err != nil {
			return nil, err
		}
		if kind == "repositories" {
			if err = json.Unmarshal(data, &result); err != nil {
				return nil, err
			}
		} else {
			children[kind] = append(children[kind], data)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, missing
	}
	for k, v := range children {
		result[k], err = json.Marshal(v)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

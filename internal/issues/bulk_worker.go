package issues

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/notifications"
)

func RunBulk(ctx context.Context, db *pgxpool.Pool) {
	for ctx.Err() == nil {
		worked, err := BulkStep(ctx, db)
		if err == nil && worked {
			continue
		}
		if err != nil && ctx.Err() == nil {
			slog.Error("bulk changes interrupted", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// BulkStep commits one result with its change. A stopped process leaves
// either both or neither, so any server can take the next turn.
func BulkStep(ctx context.Context, db *pgxpool.Pool) (bool, error) {
	var worked bool
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var locked bool
		if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(712409)").Scan(&locked); err != nil || !locked {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM bulk_jobs WHERE id IN (
			SELECT id FROM bulk_jobs WHERE finished < now()-interval '14 days' ORDER BY finished LIMIT 10)`); err != nil {
			return err
		}
		var job int64
		var owner, action string
		var notify bool
		var edits []byte
		err := tx.QueryRow(ctx, `SELECT id,owner,action,notify,edits FROM bulk_jobs WHERE finished IS NULL
			ORDER BY updated,id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&job, &owner, &action, &notify, &edits)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		worked = true
		people, err := auth.ReadUsers(ctx, tx, []string{owner})
		if err != nil {
			return err
		}
		u := people[owner]
		if !u.Active {
			return finishBulk(ctx, tx, job, "CANCELLED")
		}
		var pos int
		var id int64
		var transition string
		var parent *int64
		if err := tx.QueryRow(ctx, `SELECT position,issue_id,transition,parent_id FROM bulk_items WHERE job=$1 AND failure IS NULL ORDER BY position LIMIT 1`, job).Scan(&pos, &id, &transition, &parent); err != nil {
			return err
		}
		message := ""
		delivery := job
		if !notify {
			delivery = 0
		}
		err = pgx.BeginFunc(ctx, tx, func(one pgx.Tx) error {
			if id == 0 {
				return errNotFound
			}
			r, err := http.NewRequestWithContext(events.InBulk(ctx, delivery), http.MethodPost, "/", nil)
			if err != nil {
				return err
			}
			r.SetPathValue("issueIdOrKey", strconv.FormatInt(id, 10))
			s := Service{DB: db}
			switch action {
			case "watch", "unwatch":
				i, err := find(r, one, u)
				if err != nil {
					return err
				}
				return watchOne(r, one, u, i, owner, action == "watch")
			case "delete":
				return s.removeOne(r, one, u)
			case "archive":
				_, err := archiveOne(r.Context(), one, u, id, true)
				return err
			case "move":
				var plan map[string]destination
				if err := json.Unmarshal(edits, &plan); err != nil {
					return err
				}
				return moveOne(r.Context(), one, u, id, plan[transition], parent)
			default:
				var in input
				if err := json.Unmarshal(edits, &in); err != nil {
					return err
				}
				in.transition = transition
				return s.changeIn(r, one, u, in)
			}
		})
		if err != nil {
			var known *httpapi.Error
			var broken *pgconn.PgError
			switch {
			case errors.As(err, &known):
			case errors.As(err, &broken) && lasting(broken.Code):
				// Trying again would fail again and hold up everyone's jobs.
				slog.Error("a bulk change failed", "job", job, "issue", id, "error", err)
				known = httpapi.Fail(http.StatusInternalServerError, "")
			default:
				return err
			}
			switch known.Status {
			case 404:
				message = "missing"
			case 403:
				message = "permission"
			default:
				message = "invalid"
				if action == "transition" {
					message = "transition"
				}
				if reason := known.Fields["move"]; action == "move" && reason != "" {
					message = reason
				}
				if known.Fields["subtasks"] != "" {
					message = "subtasks"
				}
				if errors.Is(known, errOnlyWithParent) {
					message = "withParent"
				}
				if known == httpapi.Archived || errors.Is(known, errArchivedProject) {
					message = "archived"
				}
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE bulk_items SET failure=$3 WHERE job=$1 AND position=$2`, job, pos, message); err != nil {
			return err
		}
		var pending bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM bulk_items WHERE job=$1 AND failure IS NULL)`, job).Scan(&pending); err != nil {
			return err
		}
		if !pending {
			return finishBulk(ctx, tx, job, "COMPLETE")
		}
		_, err = tx.Exec(ctx, `UPDATE bulk_jobs SET status='RUNNING', updated=clock_timestamp() WHERE id=$1`, job)
		return err
	})
	return worked, err
}

// lasting says whether an error of the database would come back. Conflicts with others,
// lost connections, a full disk and a stopping server pass, so those are tried again.
func lasting(code string) bool {
	return !slices.Contains([]string{"08", "40", "53", "55", "57", "58"}, code[:min(2, len(code))])
}

func finishBulk(ctx context.Context, tx pgx.Tx, job int64, status string) error {
	if err := notifications.FinishBulk(ctx, tx, job); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE bulk_jobs SET status=$2,finished=statement_timestamp(),updated=statement_timestamp(),edits='{}' WHERE id=$1`, job, status)
	return err
}

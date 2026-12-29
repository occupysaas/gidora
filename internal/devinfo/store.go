package devinfo

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// What a program can have stored.
const most = 10000

// The caller holds the program row. Repository and child sequences are independent.
func (b submission) save(ctx context.Context, tx pgx.Tx, u auth.User) error {
	batch := &pgx.Batch{}
	for _, i := range b.items {
		batch.Queue(`INSERT INTO development(client,kind,repository,entity,environment,run,version,updated,properties,data)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
 ON CONFLICT(client,repository,kind,entity,environment,run) DO UPDATE
 SET version=excluded.version,updated=excluded.updated,properties=excluded.properties,data=excluded.data
 WHERE development.version<excluded.version RETURNING id`,
			u.Program, i.kind, i.repository, i.entity, i.environment, i.run, i.version, i.updated, b.tags, i.data)
	}
	if batch.Len() == 0 {
		return nil
	}
	results := tx.SendBatch(ctx, batch)
	var changed []int64
	var refs references
	for _, i := range b.items {
		var id int64
		err := results.QueryRow().Scan(&id)
		if err == pgx.ErrNoRows {
			continue
		}
		if err != nil {
			_ = results.Close()
			return err
		}
		changed = append(changed, id)
		for _, key := range i.keys {
			refs.add(id, key)
		}
	}
	if err := results.Close(); err != nil {
		return err
	}
	if len(changed) == 0 {
		return nil
	}
	if err := refs.link(ctx, tx, u.AccountID, changed); err != nil {
		return err
	}
	// The oldest make room, so a build server never has to clean up. Repositories
	// stay, because their children need them.
	var count, repositories int
	if err := tx.QueryRow(ctx, "SELECT count(*),count(*) FILTER (WHERE kind='repositories') FROM development WHERE client=$1", u.Program).Scan(&count, &repositories); err != nil {
		return err
	}
	if repositories > most/2 {
		return httpapi.Fail(400, "Remove repositories before sending more.")
	}
	if count <= most {
		return nil
	}
	_, err := tx.Exec(ctx, `DELETE FROM development WHERE id IN (
 SELECT id FROM development WHERE client=$1 AND kind<>'repositories' ORDER BY updated,id LIMIT $2)`, u.Program, count-most)
	return err
}

type references struct {
	items, ids, numbers []int64
	projects            []string
}

func (refs *references) add(item int64, key string) {
	project, s, ok := strings.Cut(strings.ToUpper(key), "-")
	var id, number int64
	var err error
	if ok {
		number, err = strconv.ParseInt(s, 10, 32)
	} else {
		project = ""
		id, err = strconv.ParseInt(key, 10, 64)
	}
	if err != nil {
		return
	}
	refs.items = append(refs.items, item)
	refs.projects = append(refs.projects, project)
	refs.numbers = append(refs.numbers, number)
	refs.ids = append(refs.ids, id)
}

func (refs references) link(ctx context.Context, tx pgx.Tx, viewer string, changed []int64) error {
	// Lock once, in ID order. Count in a new snapshot after concurrent senders finish.
	rows, err := tx.Query(ctx, `SELECT i.id,k.item FROM unnest($2::bigint[],$3::text[],$4::bigint[],$5::bigint[]) k(item,project,num,id)
 JOIN issues i ON i.id=CASE WHEN k.project<>'' THEN issue_with_key(k.project,k.num) ELSE k.id END
 WHERE `+access.VisibleIssue("i", "$1")+` AND `+access.Listed("i")+` ORDER BY i.id FOR UPDATE OF i`, viewer, refs.items, refs.projects, refs.numbers, refs.ids)
	if err != nil {
		return err
	}
	var ids, items []int64
	for rows.Next() {
		var id, item int64
		if err = rows.Scan(&id, &item); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM development_links WHERE item=ANY($1)", changed); err != nil || len(ids) == 0 {
		return err
	}
	_, err = tx.Exec(ctx, `WITH pairs AS (SELECT DISTINCT * FROM unnest($1::bigint[],$2::bigint[]) p(issue_id,item)),
 ranked AS (SELECT *,row_number() OVER (PARTITION BY issue_id ORDER BY item) AS n FROM pairs)
 INSERT INTO development_links(issue_id,item)
 SELECT r.issue_id,r.item FROM ranked r JOIN issues i ON i.id=r.issue_id
 WHERE `+access.VisibleIssue("i", "$3")+` AND `+access.Listed("i")+`
 AND n <= 1000-(SELECT count(*) FROM development_links l WHERE l.issue_id=r.issue_id)`, ids, items, viewer)
	return err
}

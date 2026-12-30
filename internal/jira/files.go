package jira

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/attachments"
	"github.com/occupysaas/gidora/internal/outbound"
)

type attachment struct {
	ID, Filename, MimeType, Created string
	Size                            *int64
	Author                          Person
}

var fileID = regexp.MustCompile(`^[0-9]+$`)
var unsafeRedirect = errors.New("unsafe Jira file redirect")

// publicAddress keeps an import out of the network that the server is in. A site's
// name and its redirects can lead anywhere.
func publicAddress(ip netip.Addr, loopback bool) bool {
	return loopback && ip.Unmap().IsLoopback() || outbound.Networks(nil).Allows(ip)
}

// Reset the deadline at each socket read, even within one piece.
type fileConn struct{ net.Conn }

func (c fileConn) Read(b []byte) (int, error) {
	if err := c.SetReadDeadline(time.Now().Add(time.Minute)); err != nil {
		return 0, err
	}
	return c.Conn.Read(b)
}

func fileTransport(loopback bool) *http.Transport {
	d := net.Dialer{Timeout: time.Minute, Control: func(_, addr string, _ syscall.RawConn) error {
		to, err := netip.ParseAddrPort(addr)
		if err != nil || !publicAddress(to.Addr(), loopback) {
			return unsafeRedirect
		}
		return nil
	}}
	return &http.Transport{
		DisableCompression:    true,
		TLSHandshakeTimeout:   time.Minute,
		ResponseHeaderTimeout: time.Minute,
		IdleConnTimeout:       time.Minute,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := d.DialContext(ctx, network, address)
			if err != nil {
				return nil, err
			}
			return fileConn{conn}, nil
		},
	}
}

func (c *Client) openFile(ctx context.Context, id string) (*http.Response, error) {
	if !fileID.MatchString(id) {
		return nil, invalid
	}
	address := c.site + platform + "attachment/content/" + id
	for redirects := 0; redirects <= 3; redirects++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return nil, unsafeRedirect
		}
		u := req.URL
		ip := net.ParseIP(strings.TrimSuffix(u.Hostname(), "."))
		local := c.loopback && ip.IsLoopback()
		if u.Hostname() == "" || u.User != nil || strings.Contains(u.Host, "%") || ip != nil && !local {
			return nil, unsafeRedirect
		}
		if u.Scheme != "https" && !(local && u.Scheme == "http") {
			return nil, unsafeRedirect
		}
		if u.Scheme+"://"+u.Host == c.site {
			req.SetBasicAuth(c.email, c.token)
		}
		res, err := c.FileTransport.RoundTrip(req)
		if err != nil {
			if errors.Is(err, unsafeRedirect) {
				return nil, unsafeRedirect
			}
			return nil, temporary
		}
		switch res.StatusCode {
		case 301, 302, 303, 307, 308:
			res.Body.Close()
			loc := res.Header.Get("Location")
			next, err := u.Parse(loc)
			if err != nil || loc == "" {
				return nil, unsafeRedirect
			}
			address = next.String()
		default:
			return res, nil
		}
	}
	return nil, unsafeRedirect
}

type savedIssue struct {
	ID          int64
	Number      int
	Remote, Key string
	Files       []attachment
	WatchCount  int
	VoteCount   int
	States      []string // what the import has already asked Jira about the issue
}

func (p *importProject) files(ctx context.Context, c *Client, out io.Writer) error {
	if err := p.discardFile(ctx); err != nil {
		return err
	}
	var after, issuesDone, processed, saved int
	var bytes int64
	for {
		rows, err := p.db.Query(ctx, `SELECT i.id,i.number,o.data->>'id',o.data->>'key',o.data#>'{fields,attachment}',
 coalesce((o.data#>>'{fields,watches,watchCount}')::int,0),
 coalesce((o.data#>>'{fields,votes,votes}')::int,0),
 ARRAY(SELECT kind FROM jira_ids m WHERE m.project_id=i.project_id AND m.site=$3
 AND m.kind=ANY($5) AND m.jira_id=o.data->>'id')
 FROM issues i JOIN jira_originals o ON o.issue_id=i.id
 WHERE i.project_id=$1 AND i.number>$2 AND `+access.VisibleIssue("i", "$4")+`
 ORDER BY i.number LIMIT 50`, p.id, after, p.site, p.admin, issueStates)
		if err != nil {
			return writeError(ctx, err)
		}
		page, err := pgx.CollectRows(rows, pgx.RowToStructByPos[savedIssue])
		if err != nil {
			return writeError(ctx, err)
		}
		if len(page) == 0 {
			return nil
		}
		for _, i := range page {
			after = i.Number
			issuesDone++
			if err := p.crowd(ctx, c, i, watchers, i.WatchCount); err != nil {
				return err
			}
			if err := p.crowd(ctx, c, i, voters, i.VoteCount); err != nil {
				return err
			}
			if err := p.webLinks(ctx, c, i); err != nil {
				return err
			}
			if c.FileLimit == 0 {
				continue
			}
			for _, f := range i.Files {
				if f.Size == nil || *f.Size < 0 || !fileID.MatchString(f.ID) {
					return invalid
				}
				var done bool
				err := p.db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM jira_ids WHERE site=$1 AND kind='attachment' AND jira_id=$2
 AND project_id=$3 AND project_id IN (SELECT visible_projects($4)))`, p.site, f.ID, p.id, p.admin).Scan(&done)
				if err != nil {
					return writeError(ctx, err)
				}
				if done {
					continue
				}
				reason, err := p.file(ctx, c, i, f)
				if err != nil {
					return err
				}
				if reason != "" {
					p.notes = append(p.notes, note{skipCode[reason], []string{i.Key, f.Filename}})
					p.add(behind, "Files skipped", 1, i.Key)
				} else {
					p.add(comes, "Files imported", 1, i.Key)
					saved++
					bytes += *f.Size
				}
				processed++
				if processed%25 == 0 {
					if _, err := fmt.Fprintf(out, "%s: %d files processed, %d imported (%.1f MiB).\n", p.project.Key, processed, saved, float64(bytes)/(1<<20)); err != nil {
						return err
					}
				}
			}
		}
		if _, err := fmt.Fprintf(out, "%s: watchers, votes, web links and files of %d issues done.\n", p.project.Key, issuesDone); err != nil {
			return err
		}
	}
}

// full is why a file stays behind when the project's limit leaves no room for it.
const full = "no room in the project"

// file saves a file, or says why it stays behind.
func (p *importProject) file(ctx context.Context, c *Client, i savedIssue, f attachment) (string, error) {
	if *f.Size > c.FileLimit {
		return "too large", nil
	}
	// Don't fetch what can't fit. storeFile checks again when it shows the file.
	room, err := attachments.Room(ctx, p.db, p.admin, p.id)
	if err != nil {
		return "", writeError(ctx, err)
	}
	if room != nil && *f.Size > *room {
		return full, nil
	}
	reason, err := p.download(ctx, c, i, f)
	if err != nil {
		return "", fmt.Errorf("%s file %s: %w", i.Key, f.ID, err)
	}
	return reason, nil
}

// The site lock allows only one pending transfer. Leave ordinary uploads alone.
func (p *importProject) discardFile(ctx context.Context) error {
	_, err := p.db.Exec(ctx, `WITH pending AS (
 DELETE FROM jira_ids WHERE site=$1 AND project_id=$2 AND kind='pending_attachment'
 AND project_id IN (SELECT visible_projects($3)) RETURNING local_id)
 DELETE FROM attachments a USING pending, issues i WHERE a.id=pending.local_id::bigint AND a.created_at IS NULL
 AND a.issue_id=i.id AND i.project_id=$2 AND `+access.VisibleIssue("i", "$3"), p.site, p.id, p.admin)
	return writeError(ctx, err)
}

var wrongSize = errors.New("wrong size")
var noRoom = errors.New(full)

func (p *importProject) download(ctx context.Context, c *Client, i savedIssue, f attachment) (string, error) {
	select {
	case c.busy <- struct{}{}:
		defer func() { <-c.busy }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	for attempt := 0; ; attempt++ {
		res, err := c.openFile(ctx, f.ID)
		var after string
		if err == nil {
			switch code := res.StatusCode; {
			case code == 200:
				err = p.storeFile(ctx, i, f, res.Body)
			case code == 403 || code == 404:
				res.Body.Close()
				return fmt.Sprintf("HTTP %d", code), nil
			case code == 429 || code >= 500:
				err = temporary
				if code == 429 || code == 503 {
					after = res.Header.Get("Retry-After")
				}
			default:
				err = fmt.Errorf("Jira file request returned HTTP %d", code)
			}
			res.Body.Close()
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err == nil {
			return "", nil
		}
		if err != temporary && err != wrongSize && err != noRoom && err != io.ErrUnexpectedEOF {
			return "", err
		}
		if cleanup := p.discardFile(ctx); cleanup != nil {
			return "", cleanup
		}
		if err == noRoom {
			return full, nil
		}
		if err == wrongSize || (err == io.ErrUnexpectedEOF && attempt == 3) {
			return "wrong size", nil
		}
		if attempt == 3 {
			return "", errors.New("Jira file download failed after four attempts")
		}
		if err := wait(ctx, retryAfter(after, attempt)); err != nil {
			return "", err
		}
	}
}

func (p *importProject) storeFile(ctx context.Context, i savedIssue, f attachment, src io.Reader) error {
	created, err := timestamp(f.Created)
	if err != nil {
		return err
	}
	var id int64
	err = p.write(ctx, func(ctx context.Context, tx pgx.Tx) error {
		authors := people{}
		authors.add(f.Author)
		if err := p.match(ctx, tx, authors); err != nil {
			return err
		}
		author := p.author(i.Key, "file author", f.Author.AccountID)
		id, err = attachments.Stage(ctx, tx, p.admin, i.ID, author, f.Filename)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO jira_ids(site,kind,jira_id,local_id,project_id)
 SELECT $1,'pending_attachment',$2,$3::bigint::text,$4 WHERE $4 IN (SELECT visible_projects($5))`, p.site, f.ID, id, p.id, p.admin)
		if err == nil && tag.RowsAffected() != 1 {
			return changed
		}
		return err
	})
	if err != nil {
		return err
	}
	size, err := attachments.StorePieces(ctx, p.db, p.admin, i.ID, id, f.MimeType, src, *f.Size)
	if errors.Is(err, attachments.ErrBroken) {
		if errors.Is(err, io.ErrUnexpectedEOF) && size < *f.Size {
			return io.ErrUnexpectedEOF
		}
		return temporary
	}
	if err != nil {
		return writeError(ctx, err)
	}
	if size != *f.Size {
		return wrongSize
	}
	fits := true
	err = p.write(ctx, func(ctx context.Context, tx pgx.Tx) error {
		// As for an upload: write has locked the row of the project, so nobody
		// else shows files in it until this ends. The check takes no lock.
		room, err := attachments.Room(ctx, tx, p.admin, p.id)
		if err != nil {
			return err
		}
		if fits = room == nil || size <= *room; !fits {
			return nil
		}
		tag, err := tx.Exec(ctx, `WITH saved AS (
 UPDATE attachments a SET created_at=$1 FROM issues i WHERE a.id=$2 AND a.issue_id=i.id AND i.project_id=$3
 AND a.created_at IS NULL AND `+access.VisibleIssue("i", "$4")+` RETURNING a.id)
 UPDATE jira_ids SET kind='attachment' FROM saved WHERE site=$5 AND kind='pending_attachment'
 AND jira_id=$6 AND project_id=$3 AND local_id=saved.id::text`, created, id, p.id, p.admin, p.site, f.ID)
		if err == nil && tag.RowsAffected() != 1 {
			return changed
		}
		return err
	})
	if err == nil && !fits {
		return noRoom
	}
	return err
}

// Keep the original change groups and names, even for files that no longer exist.
func (p *importProject) fileHistory(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `WITH files AS NOT MATERIALIZED (
 SELECT a.issue_id,m.jira_id,m.local_id FROM jira_ids m JOIN attachments a ON a.id::text=m.local_id
 WHERE m.site=$1 AND m.kind='attachment' AND m.project_id=$2 AND m.project_id IN (SELECT visible_projects($3)))
 UPDATE issue_changes c SET items=(
 SELECT jsonb_agg(CASE WHEN item->>'fieldId'='jira_attachment'
 THEN (item-'fieldId'-'from'-'to') || jsonb_strip_nulls(jsonb_build_object('from',old.local_id,'to',new.local_id))
 ELSE item END ORDER BY n)
 FROM jsonb_array_elements(c.items) WITH ORDINALITY AS entries(item,n)
 LEFT JOIN files old ON old.issue_id=c.issue_id AND old.jira_id=item->>'from'
 LEFT JOIN files new ON new.issue_id=c.issue_id AND new.jira_id=item->>'to')
 FROM issues i WHERE c.issue_id=i.id AND i.project_id=$2 AND c.items @> '[{"fieldId":"jira_attachment"}]'
 AND `+access.VisibleIssue("i", "$3"), p.site, p.id, p.admin)
	return err
}

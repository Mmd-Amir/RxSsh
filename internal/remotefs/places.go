package remotefs

import (
	"context"
	"strings"

	"rxssh/internal/db"
	"rxssh/internal/errs"
)

// Bookmarks (favorite paths) and path history. server 0 means the local
// file manager.

type Bookmark struct {
	ID       int64  `json:"id"`
	ServerID int64  `json:"serverId"`
	Path     string `json:"path"`
	Name     string `json:"name"`
}

func (f *FS) Bookmarks(ctx context.Context, server int64) ([]Bookmark, error) {
	rows, err := f.db.QueryContext(ctx, `SELECT id, server_id, path, name FROM bookmarks WHERE server_id=? ORDER BY name COLLATE NOCASE, path`, server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bookmark{}
	for rows.Next() {
		var b Bookmark
		if err := rows.Scan(&b.ID, &b.ServerID, &b.Path, &b.Name); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (f *FS) AddBookmark(ctx context.Context, server int64, p, name string) error {
	p = strings.TrimSpace(p)
	if p == "" || len(p) > 4096 {
		return errs.New(errs.CodeInvalid, "invalid path")
	}
	_, err := f.db.ExecContext(ctx, `INSERT INTO bookmarks(server_id, path, name, created_at) VALUES(?,?,?,?)
		ON CONFLICT(server_id, path) DO UPDATE SET name=excluded.name`, server, p, strings.TrimSpace(name), db.Now())
	return err
}

func (f *FS) RemoveBookmark(ctx context.Context, id int64) error {
	_, err := f.db.ExecContext(ctx, `DELETE FROM bookmarks WHERE id=?`, id)
	return err
}

func (f *FS) recordPath(ctx context.Context, server int64, p string) {
	_, _ = f.db.ExecContext(ctx, `INSERT INTO path_history(server_id, path, visited_at) VALUES(?,?,?)
		ON CONFLICT(server_id, path) DO UPDATE SET visited_at=excluded.visited_at`, server, p, db.Now())
}

func (f *FS) PathHistory(ctx context.Context, server int64, limit int) ([]string, error) {
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	rows, err := f.db.QueryContext(ctx, `SELECT path FROM path_history WHERE server_id=? ORDER BY visited_at DESC LIMIT ?`, server, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// RecordLocalPath stores local file manager history.
func (f *FS) RecordLocalPath(ctx context.Context, p string) { f.recordPath(ctx, 0, p) }

func (f *FS) PrunePathHistory(ctx context.Context) {
	_, _ = f.db.ExecContext(ctx, `DELETE FROM path_history WHERE id NOT IN (SELECT id FROM path_history ORDER BY visited_at DESC LIMIT 3000)`)
}

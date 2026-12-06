package transfer

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"rxssh/internal/db"
	"rxssh/internal/errs"
)

// Item is one queued file (or folder to create). It is persisted in SQLite
// so the queue survives crashes, restarts and network loss.
type Item struct {
	ID           int64  `json:"id"`
	BatchID      string `json:"batchId"`
	BatchLabel   string `json:"batchLabel"`
	ServerID     int64  `json:"serverId"`
	DestServerID int64  `json:"destServerId"`
	Direction    string `json:"direction"` // upload | download | relay
	IsDir        bool   `json:"isDir"`
	Src          string `json:"src"`
	Dst          string `json:"dst"`
	Size         int64  `json:"size"`
	Confirmed    int64  `json:"confirmed"`
	Status       string `json:"status"`
	Priority     int    `json:"priority"`
	Attempts     int    `json:"attempts"`
	ErrorCode    string `json:"errorCode"`
	ErrorDetail  string `json:"errorDetail"`
	SrcMtime     int64  `json:"srcMtime"`
	SrcSize      int64  `json:"srcSize"`
	Verify       bool   `json:"verify"`
	SHA256       string `json:"sha256"`
	Conflict     string `json:"conflict"`
	Note         string `json:"note"`
	AvgSpeed     int64  `json:"avgSpeed"`
	CreatedAt    int64  `json:"createdAt"`
	StartedAt    int64  `json:"startedAt"`
	UpdatedAt    int64  `json:"updatedAt"`
	FinishedAt   int64  `json:"finishedAt"`

	// Runtime-only fields.
	Transferred int64  `json:"transferred"`
	Speed       int64  `json:"speed"`
	ETA         int64  `json:"eta"`
	Phase       string `json:"phase"`
	NextRetryAt int64  `json:"nextRetryAt"`
}

const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusPaused    = "paused"
	StatusWaiting   = "waiting"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
	StatusSkipped   = "skipped"
)

func isActive(s string) bool {
	return s == StatusQueued || s == StatusRunning || s == StatusWaiting || s == StatusPaused
}

type Store struct{ db *db.DB }

const itemCols = `id, batch_id, batch_label, server_id, dest_server_id, direction, is_dir, src_path, dst_path, size, confirmed, status, priority,
	attempts, error_code, error_detail, src_mtime, src_size, verify, sha256, conflict, note, avg_speed, created_at, started_at, updated_at, finished_at`

type rowScanner interface{ Scan(dest ...any) error }

func scanItem(r rowScanner) (Item, error) {
	var it Item
	err := r.Scan(&it.ID, &it.BatchID, &it.BatchLabel, &it.ServerID, &it.DestServerID, &it.Direction, &it.IsDir, &it.Src, &it.Dst,
		&it.Size, &it.Confirmed, &it.Status, &it.Priority, &it.Attempts, &it.ErrorCode, &it.ErrorDetail, &it.SrcMtime, &it.SrcSize,
		&it.Verify, &it.SHA256, &it.Conflict, &it.Note, &it.AvgSpeed, &it.CreatedAt, &it.StartedAt, &it.UpdatedAt, &it.FinishedAt)
	it.Transferred = it.Confirmed
	return it, err
}

func (s *Store) query(ctx context.Context, q string, args ...any) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) Get(ctx context.Context, id int64) (Item, error) {
	it, err := scanItem(s.db.QueryRowContext(ctx, `SELECT `+itemCols+` FROM transfers WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return it, errs.New(errs.CodeNotFound, "transfer not found")
	}
	return it, err
}

// List returns active items plus the most recent finished ones.
func (s *Store) List(ctx context.Context, finishedLimit int) ([]Item, error) {
	if finishedLimit <= 0 || finishedLimit > 5000 {
		finishedLimit = 500
	}
	return s.query(ctx, `SELECT `+itemCols+` FROM transfers WHERE status IN ('queued','running','paused','waiting')
		UNION ALL SELECT * FROM (SELECT `+itemCols+` FROM transfers WHERE status NOT IN ('queued','running','paused','waiting') ORDER BY finished_at DESC, id DESC LIMIT ?)
		ORDER BY id`, finishedLimit)
}

// Runnable returns queued/waiting items in scheduling order.
func (s *Store) Runnable(ctx context.Context, limit int) ([]Item, error) {
	return s.query(ctx, `SELECT `+itemCols+` FROM transfers WHERE status IN ('queued','waiting') ORDER BY priority DESC, id ASC LIMIT ?`, limit)
}

func (s *Store) Insert(ctx context.Context, items []Item) error {
	return s.db.Tx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `INSERT INTO transfers(batch_id, batch_label, server_id, dest_server_id, direction, is_dir, src_path, dst_path,
			size, confirmed, status, priority, verify, conflict, src_size, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?,0,'queued',?,?,?,-1,?,?)`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		now := db.Now()
		for _, it := range items {
			if _, err := stmt.ExecContext(ctx, it.BatchID, it.BatchLabel, it.ServerID, it.DestServerID, it.Direction, it.IsDir, it.Src, it.Dst,
				it.Size, it.Priority, it.Verify, it.Conflict, now, now); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) SetStatus(ctx context.Context, id int64, status string) error {
	now := db.Now()
	var fin int64
	if status == StatusCompleted || status == StatusFailed || status == StatusCancelled || status == StatusSkipped {
		fin = now
	}
	_, err := s.db.ExecContext(ctx, `UPDATE transfers SET status=?, updated_at=?, finished_at=? WHERE id=?`, status, now, fin, id)
	return err
}

func (s *Store) MarkStarted(ctx context.Context, id int64) error {
	now := db.Now()
	_, err := s.db.ExecContext(ctx, `UPDATE transfers SET status='running', started_at=CASE WHEN started_at=0 THEN ? ELSE started_at END,
		error_code='', error_detail='', updated_at=? WHERE id=?`, now, now, id)
	return err
}

// SetConfirmed persists the verified offset (bytes known to be on the
// destination). It only ever lags behind the real position, never leads it.
func (s *Store) SetConfirmed(ctx context.Context, id, offset int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE transfers SET confirmed=?, updated_at=? WHERE id=?`, offset, db.Now(), id)
	return err
}

func (s *Store) SetSource(ctx context.Context, id, size, mtime int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE transfers SET src_size=?, src_mtime=?, size=?, updated_at=? WHERE id=?`, size, mtime, size, db.Now(), id)
	return err
}

func (s *Store) SetDst(ctx context.Context, id int64, dst string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE transfers SET dst_path=?, updated_at=? WHERE id=?`, dst, db.Now(), id)
	return err
}

func (s *Store) Fail(ctx context.Context, id int64, status string, e *errs.Error, attempts int) error {
	code, detail := "", ""
	if e != nil {
		code, detail = string(e.Code), e.Detail
	}
	if len(detail) > 2000 {
		detail = detail[:2000]
	}
	now := db.Now()
	var fin int64
	if status == StatusFailed || status == StatusCancelled {
		fin = now
	}
	_, err := s.db.ExecContext(ctx, `UPDATE transfers SET status=?, error_code=?, error_detail=?, attempts=?, updated_at=?, finished_at=? WHERE id=?`,
		status, code, detail, attempts, now, fin, id)
	return err
}

func (s *Store) Complete(ctx context.Context, id int64, status string, size int64, sha, note string, avgSpeed int64) error {
	now := db.Now()
	_, err := s.db.ExecContext(ctx, `UPDATE transfers SET status=?, confirmed=?, size=?, sha256=?, note=?, avg_speed=?, error_code='', error_detail='',
		updated_at=?, finished_at=? WHERE id=?`, status, size, size, sha, note, avgSpeed, now, now, id)
	return err
}

func (s *Store) SetPriority(ctx context.Context, id int64, p int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE transfers SET priority=?, updated_at=? WHERE id=?`, p, db.Now(), id)
	return err
}

// ResetToZero forgets resume state so the transfer restarts from byte 0.
func (s *Store) ResetToZero(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE transfers SET confirmed=0, src_size=-1, src_mtime=0, attempts=0, status='queued', error_code='', error_detail='',
		finished_at=0, updated_at=? WHERE id=?`, db.Now(), id)
	return err
}

func (s *Store) Requeue(ctx context.Context, id int64, resetAttempts bool) error {
	q := `UPDATE transfers SET status='queued', error_code='', error_detail='', finished_at=0, updated_at=? WHERE id=?`
	if resetAttempts {
		q = `UPDATE transfers SET status='queued', attempts=0, error_code='', error_detail='', finished_at=0, updated_at=? WHERE id=?`
	}
	_, err := s.db.ExecContext(ctx, q, db.Now(), id)
	return err
}

func (s *Store) Delete(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM transfers WHERE id=? AND status NOT IN ('running')`, id)
	return err
}

func (s *Store) ClearFinished(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM transfers WHERE status IN ('completed','cancelled','skipped','failed')`)
	return err
}

// RecoverOnStart fixes items left "running" by a crash or shutdown.
func (s *Store) RecoverOnStart(ctx context.Context, autoResume bool) error {
	target := StatusPaused
	if autoResume {
		target = StatusQueued
	}
	_, err := s.db.ExecContext(ctx, `UPDATE transfers SET status=?, updated_at=? WHERE status IN ('running','waiting')`, target, db.Now())
	if err != nil {
		return err
	}
	// Keep history bounded.
	_, err = s.db.ExecContext(ctx, `DELETE FROM transfers WHERE status IN ('completed','skipped','cancelled') AND id NOT IN
		(SELECT id FROM transfers WHERE status IN ('completed','skipped','cancelled') ORDER BY finished_at DESC LIMIT 5000)`)
	return err
}

// BulkStatus changes all items matching from-statuses.
func (s *Store) BulkStatus(ctx context.Context, from []string, to string) ([]int64, error) {
	if len(from) == 0 {
		return nil, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(from)), ",")
	args := make([]any, 0, len(from))
	for _, f := range from {
		args = append(args, f)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM transfers WHERE status IN (`+ph+`)`, args...)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	upd := append([]any{to, db.Now()}, args...)
	_, err = s.db.ExecContext(ctx, `UPDATE transfers SET status=?, updated_at=? WHERE status IN (`+ph+`)`, upd...)
	return ids, err
}

// Counts returns how many items are in each active state.
func (s *Store) Counts(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM transfers GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

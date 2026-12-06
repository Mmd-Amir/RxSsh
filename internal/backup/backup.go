// Package backup creates consistent database backups and stages restores.
// A restore is applied on the next start (before the database is opened),
// so no live connection ever sees a half-replaced file.
package backup

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"rxssh/internal/db"
	"rxssh/internal/errs"
)

const pendingName = "restore.pending"

// Create writes a backup of the live database to dst.
func Create(d *db.DB, dst string) error {
	if dst == "" {
		return errs.New(errs.CodeInvalid, "no destination")
	}
	if _, err := os.Stat(dst); err == nil {
		if err := os.Remove(dst); err != nil {
			return errs.Classify(err)
		}
	}
	if err := d.BackupTo(dst); err != nil {
		return errs.Wrap(errs.CodeInternal, err)
	}
	return nil
}

// AutoBackup keeps a rolling daily copy in the backups folder.
func AutoBackup(d *db.DB, dir string, keep int) {
	name := filepath.Join(dir, "rxssh-"+time.Now().Format("20060102")+".db")
	if _, err := os.Stat(name); err == nil {
		return
	}
	_ = d.BackupTo(name)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".db" {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	for len(files) > keep {
		_ = os.Remove(files[0])
		files = files[1:]
	}
}

// Validate checks that src is an RX SSH database.
func Validate(src string) error {
	conn, err := sql.Open("sqlite", src+"?mode=ro")
	if err != nil {
		return errs.Wrap(errs.CodeInvalid, err)
	}
	defer conn.Close()
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('servers','settings','transfers','schema_migrations')`).Scan(&n); err != nil {
		return errs.New(errs.CodeInvalid, "not a valid RX SSH backup: "+err.Error())
	}
	if n < 4 {
		return errs.New(errs.CodeInvalid, "not a valid RX SSH backup")
	}
	var v int
	_ = conn.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&v)
	if v > db.SchemaVersion() {
		return errs.New(errs.CodeUnsupported, fmt.Sprintf("backup is from a newer version (schema %d)", v))
	}
	return nil
}

// Stage copies src next to the live database; it is applied on restart.
func Stage(src, dataDir string) error {
	if err := Validate(src); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return errs.Classify(err)
	}
	defer in.Close()
	tmp := filepath.Join(dataDir, pendingName+".tmp")
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return errs.Classify(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return errs.Classify(err)
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return errs.Classify(err)
	}
	out.Close()
	return os.Rename(tmp, filepath.Join(dataDir, pendingName))
}

// ApplyPending swaps in a staged restore. Call before db.Open.
func ApplyPending(dataDir, dbPath string) (bool, error) {
	pending := filepath.Join(dataDir, pendingName)
	if _, err := os.Stat(pending); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	stamp := time.Now().Format("20060102-150405")
	if _, err := os.Stat(dbPath); err == nil {
		_ = os.Rename(dbPath, dbPath+".before-restore-"+stamp)
	}
	_ = os.Remove(dbPath + "-wal")
	_ = os.Remove(dbPath + "-shm")
	if err := os.Rename(pending, dbPath); err != nil {
		return false, err
	}
	return true, nil
}

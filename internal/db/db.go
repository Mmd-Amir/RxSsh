// Package db is the database manager: SQLite (pure Go driver) in WAL mode
// with versioned migrations. All statements are executed through a single
// connection so concurrent writers never hit SQLITE_BUSY; callers must close
// *sql.Rows before issuing another statement.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"time"

	_ "modernc.org/sqlite"
)

type DB struct {
	*sql.DB
	Path string
}

// Open opens (or creates) the database at path and applies migrations.
func Open(path string) (*DB, error) {
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(10000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_txlock", "immediate")
	dsn := path + "?" + q.Encode()
	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	sqldb.SetMaxOpenConns(1)
	sqldb.SetMaxIdleConns(1)
	sqldb.SetConnMaxLifetime(0)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := sqldb.PingContext(ctx); err != nil {
		sqldb.Close()
		return nil, fmt.Errorf("open database: %w", err)
	}
	d := &DB{DB: sqldb, Path: path}
	if err := d.migrate(ctx); err != nil {
		sqldb.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	return d, nil
}

// Tx runs fn inside a transaction.
func (d *DB) Tx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Checkpoint flushes the WAL into the main database file.
func (d *DB) Checkpoint() {
	_, _ = d.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
}

// BackupTo writes a consistent copy of the database to dst.
func (d *DB) BackupTo(dst string) error {
	_, err := d.Exec("VACUUM INTO ?", dst)
	return err
}

func Now() int64 { return time.Now().Unix() }

func (d *DB) migrate(ctx context.Context) error {
	if _, err := d.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`); err != nil {
		return err
	}
	var current int
	if err := d.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
		return err
	}
	for i, stmt := range migrations {
		v := i + 1
		if v <= current {
			continue
		}
		err := d.Tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("migration %d: %w", v, err)
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`, v, Now())
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// SchemaVersion returns the latest migration version this build knows.
func SchemaVersion() int { return len(migrations) }

var migrations = []string{
	// 1: base schema
	`
CREATE TABLE settings (
	key        TEXT PRIMARY KEY,
	value      TEXT NOT NULL,
	updated_at INTEGER NOT NULL
);

CREATE TABLE server_groups (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL,
	color      TEXT NOT NULL DEFAULT '',
	sort       INTEGER NOT NULL DEFAULT 0,
	collapsed  INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);

CREATE TABLE servers (
	id                INTEGER PRIMARY KEY AUTOINCREMENT,
	name              TEXT NOT NULL,
	host              TEXT NOT NULL,
	port              INTEGER NOT NULL DEFAULT 22,
	username          TEXT NOT NULL DEFAULT '',
	auth_method       TEXT NOT NULL DEFAULT 'auto',
	password_enc      BLOB,
	key_path          TEXT NOT NULL DEFAULT '',
	private_key_enc   BLOB,
	passphrase_enc    BLOB,
	group_id          INTEGER REFERENCES server_groups(id) ON DELETE SET NULL,
	jump_server_id    INTEGER REFERENCES servers(id) ON DELETE SET NULL,
	favorite          INTEGER NOT NULL DEFAULT 0,
	color             TEXT NOT NULL DEFAULT '',
	icon              TEXT NOT NULL DEFAULT 'server',
	notes             TEXT NOT NULL DEFAULT '',
	keepalive_sec     INTEGER NOT NULL DEFAULT 0,
	persist_session   TEXT NOT NULL DEFAULT '',
	startup_dir       TEXT NOT NULL DEFAULT '',
	term_type         TEXT NOT NULL DEFAULT '',
	sort              INTEGER NOT NULL DEFAULT 0,
	connect_count     INTEGER NOT NULL DEFAULT 0,
	last_connected_at INTEGER NOT NULL DEFAULT 0,
	created_at        INTEGER NOT NULL,
	updated_at        INTEGER NOT NULL
);
CREATE INDEX servers_group ON servers(group_id);

CREATE TABLE known_hosts (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	host         TEXT NOT NULL,
	port         INTEGER NOT NULL,
	key_type     TEXT NOT NULL,
	fingerprint  TEXT NOT NULL,
	public_key   TEXT NOT NULL,
	added_at     INTEGER NOT NULL,
	last_seen_at INTEGER NOT NULL DEFAULT 0,
	UNIQUE(host, port, key_type)
);

CREATE TABLE connection_history (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	server_id   INTEGER NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
	started_at  INTEGER NOT NULL,
	ended_at    INTEGER NOT NULL DEFAULT 0,
	status      TEXT NOT NULL,
	error       TEXT NOT NULL DEFAULT '',
	latency_ms  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX connection_history_server ON connection_history(server_id, started_at);

CREATE TABLE command_categories (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL,
	color      TEXT NOT NULL DEFAULT '',
	sort       INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);

CREATE TABLE commands (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	name        TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	body        TEXT NOT NULL,
	category_id INTEGER REFERENCES command_categories(id) ON DELETE SET NULL,
	favorite    INTEGER NOT NULL DEFAULT 0,
	pinned      INTEGER NOT NULL DEFAULT 0,
	confirm     INTEGER NOT NULL DEFAULT 0,
	run_count   INTEGER NOT NULL DEFAULT 0,
	last_run_at INTEGER NOT NULL DEFAULT 0,
	created_at  INTEGER NOT NULL,
	updated_at  INTEGER NOT NULL
);

CREATE TABLE command_runs (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	command_id  INTEGER NOT NULL REFERENCES commands(id) ON DELETE CASCADE,
	server_id   INTEGER,
	server_name TEXT NOT NULL DEFAULT '',
	rendered    TEXT NOT NULL,
	executed    INTEGER NOT NULL DEFAULT 0,
	at          INTEGER NOT NULL
);
CREATE INDEX command_runs_at ON command_runs(at);

CREATE TABLE bookmarks (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	server_id  INTEGER NOT NULL DEFAULT 0,
	path       TEXT NOT NULL,
	name       TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	UNIQUE(server_id, path)
);

CREATE TABLE path_history (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	server_id  INTEGER NOT NULL,
	path       TEXT NOT NULL,
	visited_at INTEGER NOT NULL,
	UNIQUE(server_id, path)
);

CREATE TABLE tunnels (
	id             INTEGER PRIMARY KEY AUTOINCREMENT,
	server_id      INTEGER NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
	name           TEXT NOT NULL,
	kind           TEXT NOT NULL,
	bind_host      TEXT NOT NULL DEFAULT '127.0.0.1',
	bind_port      INTEGER NOT NULL,
	target_host    TEXT NOT NULL DEFAULT '',
	target_port    INTEGER NOT NULL DEFAULT 0,
	auto_start     INTEGER NOT NULL DEFAULT 0,
	auto_reconnect INTEGER NOT NULL DEFAULT 1,
	created_at     INTEGER NOT NULL,
	updated_at     INTEGER NOT NULL
);

CREATE TABLE transfers (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	batch_id        TEXT NOT NULL DEFAULT '',
	batch_label     TEXT NOT NULL DEFAULT '',
	server_id       INTEGER NOT NULL,
	dest_server_id  INTEGER NOT NULL DEFAULT 0,
	direction       TEXT NOT NULL,
	is_dir          INTEGER NOT NULL DEFAULT 0,
	src_path        TEXT NOT NULL,
	dst_path        TEXT NOT NULL,
	size            INTEGER NOT NULL DEFAULT 0,
	confirmed       INTEGER NOT NULL DEFAULT 0,
	status          TEXT NOT NULL,
	priority        INTEGER NOT NULL DEFAULT 0,
	attempts        INTEGER NOT NULL DEFAULT 0,
	error_code      TEXT NOT NULL DEFAULT '',
	error_detail    TEXT NOT NULL DEFAULT '',
	src_mtime       INTEGER NOT NULL DEFAULT 0,
	src_size        INTEGER NOT NULL DEFAULT -1,
	verify          INTEGER NOT NULL DEFAULT 0,
	sha256          TEXT NOT NULL DEFAULT '',
	conflict        TEXT NOT NULL DEFAULT 'rename',
	note            TEXT NOT NULL DEFAULT '',
	avg_speed       INTEGER NOT NULL DEFAULT 0,
	created_at      INTEGER NOT NULL,
	started_at      INTEGER NOT NULL DEFAULT 0,
	updated_at      INTEGER NOT NULL,
	finished_at     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX transfers_status ON transfers(status, priority, id);
CREATE INDEX transfers_batch ON transfers(batch_id);
`,
	// 2: stable identities and local cloud sync state.
	`
ALTER TABLE servers ADD COLUMN sync_id TEXT NOT NULL DEFAULT '';
UPDATE servers SET sync_id = lower(hex(randomblob(16)));
CREATE UNIQUE INDEX servers_sync_id ON servers(sync_id);
CREATE TRIGGER servers_assign_sync_id AFTER INSERT ON servers
WHEN NEW.sync_id = '' BEGIN
	UPDATE servers SET sync_id = lower(hex(randomblob(16))) WHERE id = NEW.id;
END;

CREATE TABLE cloud_sync (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	owner TEXT NOT NULL DEFAULT '',
	baseline BLOB,
	session BLOB,
	project_url TEXT NOT NULL DEFAULT '',
	publishable_key TEXT NOT NULL DEFAULT ''
);
INSERT INTO cloud_sync(id) VALUES(1);
`,
}

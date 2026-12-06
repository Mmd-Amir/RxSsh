// Package servers manages saved server profiles, groups, connection history
// and known hosts. Secrets are sealed with the DPAPI vault; the frontend only
// ever learns whether a secret is set, never its value.
package servers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"rxssh/internal/db"
	"rxssh/internal/errs"
	"rxssh/internal/sshx"
	"rxssh/internal/vault"
)

type Server struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	Username        string `json:"username"`
	AuthMethod      string `json:"authMethod"`
	HasPassword     bool   `json:"hasPassword"`
	KeyPath         string `json:"keyPath"`
	HasPrivateKey   bool   `json:"hasPrivateKey"`
	HasPassphrase   bool   `json:"hasPassphrase"`
	GroupID         int64  `json:"groupId"`
	JumpServerID    int64  `json:"jumpServerId"`
	Favorite        bool   `json:"favorite"`
	Color           string `json:"color"`
	Icon            string `json:"icon"`
	Notes           string `json:"notes"`
	KeepAliveSec    int    `json:"keepAliveSec"`
	PersistSession  string `json:"persistSession"`
	StartupDir      string `json:"startupDir"`
	TermType        string `json:"termType"`
	Sort            int    `json:"sort"`
	ConnectCount    int    `json:"connectCount"`
	LastConnectedAt int64  `json:"lastConnectedAt"`
	CreatedAt       int64  `json:"createdAt"`
	UpdatedAt       int64  `json:"updatedAt"`
}

// SecretInput describes how to change a secret on save:
// action "keep" leaves it, "set" replaces it with Value, "clear" removes it.
type SecretInput struct {
	Action string `json:"action"`
	Value  string `json:"value"`
}

// ServerInput is what the edit form sends.
type ServerInput struct {
	Server
	Password   SecretInput `json:"password"`
	PrivateKey SecretInput `json:"privateKey"`
	Passphrase SecretInput `json:"passphrase"`
}

type Group struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Sort      int    `json:"sort"`
	Collapsed bool   `json:"collapsed"`
}

type HistoryEntry struct {
	ID         int64  `json:"id"`
	ServerID   int64  `json:"serverId"`
	ServerName string `json:"serverName"`
	StartedAt  int64  `json:"startedAt"`
	EndedAt    int64  `json:"endedAt"`
	Status     string `json:"status"`
	Error      string `json:"error"`
	LatencyMs  int64  `json:"latencyMs"`
}

type Store struct{ db *db.DB }

func NewStore(d *db.DB) *Store { return &Store{db: d} }

const serverCols = `id, name, host, port, username, auth_method,
	password_enc IS NOT NULL AND length(password_enc) > 0,
	key_path,
	private_key_enc IS NOT NULL AND length(private_key_enc) > 0,
	passphrase_enc IS NOT NULL AND length(passphrase_enc) > 0,
	COALESCE(group_id, 0), COALESCE(jump_server_id, 0), favorite, color, icon, notes,
	keepalive_sec, persist_session, startup_dir, term_type, sort, connect_count, last_connected_at, created_at, updated_at`

type scanner interface{ Scan(dest ...any) error }

func scanServer(r scanner) (Server, error) {
	var s Server
	err := r.Scan(&s.ID, &s.Name, &s.Host, &s.Port, &s.Username, &s.AuthMethod,
		&s.HasPassword, &s.KeyPath, &s.HasPrivateKey, &s.HasPassphrase,
		&s.GroupID, &s.JumpServerID, &s.Favorite, &s.Color, &s.Icon, &s.Notes,
		&s.KeepAliveSec, &s.PersistSession, &s.StartupDir, &s.TermType, &s.Sort, &s.ConnectCount, &s.LastConnectedAt, &s.CreatedAt, &s.UpdatedAt)
	return s, err
}

func (st *Store) List(ctx context.Context) ([]Server, error) {
	rows, err := st.db.QueryContext(ctx, `SELECT `+serverCols+` FROM servers ORDER BY sort, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Server{}
	for rows.Next() {
		s, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (st *Store) Get(ctx context.Context, id int64) (Server, error) {
	s, err := scanServer(st.db.QueryRowContext(ctx, `SELECT `+serverCols+` FROM servers WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return s, errs.New(errs.CodeNotFound, "server not found")
	}
	return s, err
}

var validAuth = map[string]bool{"auto": true, "password": true, "key": true, "agent": true, "keyboard": true}

func validate(in *ServerInput) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Host = strings.TrimSpace(in.Host)
	in.Username = strings.TrimSpace(in.Username)
	if in.Host == "" {
		return errs.New(errs.CodeInvalid, "host is required").WithParam("field", "host")
	}
	if strings.ContainsAny(in.Host, " \t/\\@") && net.ParseIP(strings.Trim(in.Host, "[]")) == nil {
		return errs.New(errs.CodeInvalid, "invalid host").WithParam("field", "host")
	}
	in.Host = strings.Trim(in.Host, "[]")
	if in.Port == 0 {
		in.Port = 22
	}
	if in.Port < 1 || in.Port > 65535 {
		return errs.New(errs.CodeInvalid, "invalid port").WithParam("field", "port")
	}
	if in.Name == "" {
		in.Name = in.Host
	}
	if len(in.Name) > 200 || len(in.Notes) > 20000 {
		return errs.New(errs.CodeInvalid, "value too long")
	}
	if !validAuth[in.AuthMethod] {
		in.AuthMethod = "auto"
	}
	switch in.PersistSession {
	case "", "tmux", "screen":
	default:
		in.PersistSession = ""
	}
	if in.Icon == "" {
		in.Icon = "server"
	}
	if in.KeepAliveSec < 0 || in.KeepAliveSec > 3600 {
		in.KeepAliveSec = 0
	}
	if in.StartupDir != "" && !strings.HasPrefix(in.StartupDir, "/") && !strings.HasPrefix(in.StartupDir, "~") {
		return errs.New(errs.CodeInvalid, "startup directory must be absolute").WithParam("field", "startupDir")
	}
	if in.PrivateKey.Action == "set" && strings.TrimSpace(in.PrivateKey.Value) != "" {
		if _, err := sshx.PublicKeyFromPrivate([]byte(in.PrivateKey.Value), []byte(passOrEmpty(in))); err != nil && !strings.Contains(strings.ToLower(err.Error()), "passphrase") {
			return errs.New(errs.CodeInvalid, "private key is not valid: "+err.Error()).WithParam("field", "privateKey")
		}
	}
	return nil
}

func passOrEmpty(in *ServerInput) string {
	if in.Passphrase.Action == "set" {
		return in.Passphrase.Value
	}
	return ""
}

// sealInput resolves a SecretInput to the column value to store.
// ok=false means "keep current value".
func sealInput(s SecretInput) (blob []byte, ok bool, err error) {
	switch s.Action {
	case "set":
		if s.Value == "" {
			return nil, true, nil
		}
		b, err := vault.Seal([]byte(s.Value))
		if err != nil {
			return nil, false, errs.Wrap(errs.CodeVaultUnavailable, err)
		}
		return b, true, nil
	case "clear":
		return nil, true, nil
	default:
		return nil, false, nil
	}
}

// Save inserts or updates a server and returns it.
func (st *Store) Save(ctx context.Context, in ServerInput) (Server, error) {
	if err := validate(&in); err != nil {
		return Server{}, err
	}
	if in.JumpServerID == in.ID && in.ID != 0 {
		in.JumpServerID = 0
	}
	if in.JumpServerID != 0 {
		if err := st.checkJumpCycle(ctx, in.ID, in.JumpServerID); err != nil {
			return Server{}, err
		}
	}
	pw, pwSet, err := sealInput(in.Password)
	if err != nil {
		return Server{}, err
	}
	pk, pkSet, err := sealInput(in.PrivateKey)
	if err != nil {
		return Server{}, err
	}
	pp, ppSet, err := sealInput(in.Passphrase)
	if err != nil {
		return Server{}, err
	}
	now := db.Now()
	nullID := func(v int64) any {
		if v == 0 {
			return nil
		}
		return v
	}
	err = st.db.Tx(ctx, func(tx *sql.Tx) error {
		if in.ID == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO servers(name, host, port, username, auth_method, key_path, group_id, jump_server_id,
				favorite, color, icon, notes, keepalive_sec, persist_session, startup_dir, term_type, sort, created_at, updated_at)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				in.Name, in.Host, in.Port, in.Username, in.AuthMethod, in.KeyPath, nullID(in.GroupID), nullID(in.JumpServerID),
				in.Favorite, in.Color, in.Icon, in.Notes, in.KeepAliveSec, in.PersistSession, in.StartupDir, in.TermType, in.Sort, now, now)
			if err != nil {
				return err
			}
			in.ID, err = res.LastInsertId()
			if err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, `UPDATE servers SET name=?, host=?, port=?, username=?, auth_method=?, key_path=?, group_id=?, jump_server_id=?,
				favorite=?, color=?, icon=?, notes=?, keepalive_sec=?, persist_session=?, startup_dir=?, term_type=?, updated_at=? WHERE id=?`,
				in.Name, in.Host, in.Port, in.Username, in.AuthMethod, in.KeyPath, nullID(in.GroupID), nullID(in.JumpServerID),
				in.Favorite, in.Color, in.Icon, in.Notes, in.KeepAliveSec, in.PersistSession, in.StartupDir, in.TermType, now, in.ID)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return errs.New(errs.CodeNotFound, "server not found")
			}
		}
		if pwSet {
			if _, err := tx.ExecContext(ctx, `UPDATE servers SET password_enc=? WHERE id=?`, pw, in.ID); err != nil {
				return err
			}
		}
		if pkSet {
			if _, err := tx.ExecContext(ctx, `UPDATE servers SET private_key_enc=? WHERE id=?`, pk, in.ID); err != nil {
				return err
			}
		}
		if ppSet {
			if _, err := tx.ExecContext(ctx, `UPDATE servers SET passphrase_enc=? WHERE id=?`, pp, in.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Server{}, err
	}
	return st.Get(ctx, in.ID)
}

func (st *Store) checkJumpCycle(ctx context.Context, self, jump int64) error {
	seen := map[int64]bool{self: true}
	cur := jump
	for depth := 0; cur != 0; depth++ {
		if seen[cur] || depth > 8 {
			return errs.New(errs.CodeInvalid, "jump host chain contains a loop").WithParam("field", "jumpServerId")
		}
		seen[cur] = true
		var next sql.NullInt64
		if err := st.db.QueryRowContext(ctx, `SELECT jump_server_id FROM servers WHERE id=?`, cur).Scan(&next); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errs.New(errs.CodeInvalid, "jump host not found").WithParam("field", "jumpServerId")
			}
			return err
		}
		cur = next.Int64
	}
	return nil
}

func (st *Store) Delete(ctx context.Context, id int64) error {
	_, err := st.db.ExecContext(ctx, `DELETE FROM servers WHERE id=?`, id)
	if err == nil {
		_, _ = st.db.ExecContext(ctx, `DELETE FROM bookmarks WHERE server_id=?`, id)
		_, _ = st.db.ExecContext(ctx, `DELETE FROM path_history WHERE server_id=?`, id)
	}
	return err
}

// Duplicate copies a profile including its sealed secrets.
func (st *Store) Duplicate(ctx context.Context, id int64, suffix string) (Server, error) {
	var newID int64
	err := st.db.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO servers(name, host, port, username, auth_method, password_enc, key_path, private_key_enc, passphrase_enc,
			group_id, jump_server_id, favorite, color, icon, notes, keepalive_sec, persist_session, startup_dir, term_type, sort, created_at, updated_at)
			SELECT name || ?, host, port, username, auth_method, password_enc, key_path, private_key_enc, passphrase_enc,
			group_id, jump_server_id, 0, color, icon, notes, keepalive_sec, persist_session, startup_dir, term_type, sort, ?, ?
			FROM servers WHERE id=?`, suffix, db.Now(), db.Now(), id)
		if err != nil {
			return err
		}
		newID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return Server{}, err
	}
	return st.Get(ctx, newID)
}

func (st *Store) SetFavorite(ctx context.Context, id int64, fav bool) error {
	_, err := st.db.ExecContext(ctx, `UPDATE servers SET favorite=?, updated_at=? WHERE id=?`, fav, db.Now(), id)
	return err
}

func (st *Store) Move(ctx context.Context, id, groupID int64, sort int) error {
	var g any
	if groupID != 0 {
		g = groupID
	}
	_, err := st.db.ExecContext(ctx, `UPDATE servers SET group_id=?, sort=?, updated_at=? WHERE id=?`, g, sort, db.Now(), id)
	return err
}

// Secrets returns decrypted credentials for dialing. Callers must wipe them.
func (st *Store) Secrets(ctx context.Context, id int64) (password, privateKey, passphrase []byte, err error) {
	var pw, pk, pp []byte
	err = st.db.QueryRowContext(ctx, `SELECT password_enc, private_key_enc, passphrase_enc FROM servers WHERE id=?`, id).Scan(&pw, &pk, &pp)
	if err != nil {
		return nil, nil, nil, err
	}
	if password, err = vault.Open(pw); err != nil {
		return nil, nil, nil, errs.Wrap(errs.CodeDecryptFailed, err)
	}
	if privateKey, err = vault.Open(pk); err != nil {
		return nil, nil, nil, errs.Wrap(errs.CodeDecryptFailed, err)
	}
	if passphrase, err = vault.Open(pp); err != nil {
		return nil, nil, nil, errs.Wrap(errs.CodeDecryptFailed, err)
	}
	return password, privateKey, passphrase, nil
}

// SavePassword implements sshx.SecretSaver.
func (st *Store) SavePassword(id int64, password []byte) error {
	b, err := vault.Seal(password)
	if err != nil {
		return err
	}
	_, err = st.db.Exec(`UPDATE servers SET password_enc=?, updated_at=? WHERE id=?`, b, db.Now(), id)
	return err
}

// SavePassphrase implements sshx.SecretSaver.
func (st *Store) SavePassphrase(id int64, pass []byte) error {
	b, err := vault.Seal(pass)
	if err != nil {
		return err
	}
	_, err = st.db.Exec(`UPDATE servers SET passphrase_enc=?, updated_at=? WHERE id=?`, b, db.Now(), id)
	return err
}

// Target builds the dial target for id, resolving the jump chain.
func (st *Store) Target(ctx context.Context, id int64, depth int) (*sshx.Target, error) {
	if depth > 8 {
		return nil, errs.New(errs.CodeInvalid, "jump host chain too deep")
	}
	s, err := st.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	pw, pk, pp, err := st.Secrets(ctx, id)
	if err != nil {
		return nil, err
	}
	t := &sshx.Target{
		ServerID: s.ID, Name: s.Name, Host: s.Host, Port: s.Port, User: s.Username,
		Auth: sshx.AuthSpec{Method: s.AuthMethod, Password: pw, PrivateKey: pk, Passphrase: pp, KeyPath: s.KeyPath},
	}
	if s.KeepAliveSec > 0 {
		t.KeepAlive = time.Duration(s.KeepAliveSec) * time.Second
	}
	if s.JumpServerID != 0 {
		j, err := st.Target(ctx, s.JumpServerID, depth+1)
		if err != nil {
			return nil, fmt.Errorf("jump host: %w", err)
		}
		t.Jump = j
	}
	return t, nil
}

// WipeTarget clears decrypted secrets in a target chain.
func WipeTarget(t *sshx.Target) {
	for t != nil {
		vault.Wipe(t.Auth.Password)
		vault.Wipe(t.Auth.PrivateKey)
		vault.Wipe(t.Auth.Passphrase)
		t = t.Jump
	}
}

// Groups

func (st *Store) Groups(ctx context.Context) ([]Group, error) {
	rows, err := st.db.QueryContext(ctx, `SELECT id, name, color, sort, collapsed FROM server_groups ORDER BY sort, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Group{}
	for rows.Next() {
		var g Group
		if err := rows.Scan(&g.ID, &g.Name, &g.Color, &g.Sort, &g.Collapsed); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (st *Store) SaveGroup(ctx context.Context, g Group) (Group, error) {
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" || len(g.Name) > 100 {
		return g, errs.New(errs.CodeInvalid, "invalid group name").WithParam("field", "name")
	}
	if g.ID == 0 {
		res, err := st.db.ExecContext(ctx, `INSERT INTO server_groups(name, color, sort, collapsed, created_at) VALUES(?,?,?,?,?)`, g.Name, g.Color, g.Sort, g.Collapsed, db.Now())
		if err != nil {
			return g, err
		}
		g.ID, _ = res.LastInsertId()
		return g, nil
	}
	_, err := st.db.ExecContext(ctx, `UPDATE server_groups SET name=?, color=?, sort=?, collapsed=? WHERE id=?`, g.Name, g.Color, g.Sort, g.Collapsed, g.ID)
	return g, err
}

func (st *Store) DeleteGroup(ctx context.Context, id int64) error {
	_, err := st.db.ExecContext(ctx, `DELETE FROM server_groups WHERE id=?`, id)
	return err
}

// History

func (st *Store) RecordConnect(ctx context.Context, id int64, latency time.Duration, status, errText string) {
	now := db.Now()
	_, _ = st.db.ExecContext(ctx, `INSERT INTO connection_history(server_id, started_at, ended_at, status, error, latency_ms) VALUES(?,?,?,?,?,?)`,
		id, now, 0, status, errText, latency.Milliseconds())
	if status == "connected" {
		_, _ = st.db.ExecContext(ctx, `UPDATE servers SET connect_count = connect_count + 1, last_connected_at=? WHERE id=?`, now, id)
	}
	_, _ = st.db.ExecContext(ctx, `DELETE FROM connection_history WHERE id NOT IN (SELECT id FROM connection_history ORDER BY id DESC LIMIT 2000)`)
}

func (st *Store) History(ctx context.Context, limit int) ([]HistoryEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := st.db.QueryContext(ctx, `SELECT h.id, h.server_id, COALESCE(s.name, ''), h.started_at, h.ended_at, h.status, h.error, h.latency_ms
		FROM connection_history h LEFT JOIN servers s ON s.id = h.server_id ORDER BY h.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryEntry{}
	for rows.Next() {
		var h HistoryEntry
		if err := rows.Scan(&h.ID, &h.ServerID, &h.ServerName, &h.StartedAt, &h.EndedAt, &h.Status, &h.Error, &h.LatencyMs); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (st *Store) ClearHistory(ctx context.Context) error {
	_, err := st.db.ExecContext(ctx, `DELETE FROM connection_history`)
	return err
}

package servers

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"

	"rxssh/internal/db"
	"rxssh/internal/vault"
)

// SyncProfile holds the portable settings for a saved SSH connection.
// Device-specific private keys, key paths and connection history stay local.
type SyncProfile struct {
	Name, Host, Username, AuthMethod, Password, Group, Jump  string
	Color, Icon, Notes, PersistSession, StartupDir, TermType string
	Port, KeepAliveSec, Sort                                 int
	Favorite                                                 bool
}

type SyncProfiles map[string]SyncProfile

type syncQuery interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (st *Store) SyncProfiles(ctx context.Context) (SyncProfiles, error) {
	return readSyncProfiles(ctx, st.db)
}

func readSyncProfiles(ctx context.Context, q syncQuery) (SyncProfiles, error) {
	rows, err := q.QueryContext(ctx, `SELECT s.sync_id, s.name, s.host, s.username, s.auth_method,
		s.password_enc, COALESCE(g.name,''), COALESCE(j.sync_id,''), s.color, s.icon, s.notes,
		s.persist_session, s.startup_dir, s.term_type, s.port, s.keepalive_sec, s.sort, s.favorite
		FROM servers s LEFT JOIN server_groups g ON g.id=s.group_id
		LEFT JOIN servers j ON j.id=s.jump_server_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := SyncProfiles{}
	for rows.Next() {
		var id string
		var p SyncProfile
		var sealed []byte
		if err := rows.Scan(&id, &p.Name, &p.Host, &p.Username, &p.AuthMethod, &sealed, &p.Group,
			&p.Jump, &p.Color, &p.Icon, &p.Notes, &p.PersistSession, &p.StartupDir, &p.TermType,
			&p.Port, &p.KeepAliveSec, &p.Sort, &p.Favorite); err != nil {
			return nil, err
		}
		password, err := vault.Open(sealed)
		if err != nil {
			return nil, errors.New("could not open a saved SSH password on this device")
		}
		p.Password = string(password)
		vault.Wipe(password)
		out[id] = p
	}
	return out, rows.Err()
}

func ValidateSyncProfiles(profiles SyncProfiles) error {
	if profiles == nil || len(profiles) > 5000 {
		return errors.New("invalid number of cloud profiles")
	}
	for id, p := range profiles {
		if raw, err := hex.DecodeString(id); err != nil || len(raw) != 16 || id != strings.ToLower(id) {
			return errors.New("invalid cloud profile ID")
		}
		in := ServerInput{Server: Server{
			Name: p.Name, Host: p.Host, Port: p.Port, Username: p.Username, AuthMethod: p.AuthMethod,
			Icon: p.Icon, Notes: p.Notes, KeepAliveSec: p.KeepAliveSec, StartupDir: p.StartupDir,
			PersistSession: p.PersistSession,
		}}
		if err := validate(&in); err != nil || p.Port == 0 || !validAuth[p.AuthMethod] {
			return errors.New("invalid SSH settings in cloud profile")
		}
		jump := p.Jump
		for depth := 0; jump != ""; depth++ {
			if jump == id || depth > 8 {
				return errors.New("merged jump hosts contain a cycle or exceed the maximum depth")
			}
			target, ok := profiles[jump]
			if !ok {
				return errors.New("merged profile refers to a missing jump host")
			}
			jump = target.Jump
		}
	}
	return nil
}

// ApplySync commits profiles and the merge baseline together. Fresh local edits
// made during a network request are left in place for the next sync.
func (st *Store) ApplySync(ctx context.Context, owner string, previous, merged SyncProfiles, baseline, session []byte) error {
	return st.db.Tx(ctx, func(tx *sql.Tx) error {
		var bound string
		if err := tx.QueryRowContext(ctx, `SELECT owner FROM cloud_sync WHERE id=1`).Scan(&bound); err != nil {
			return err
		}
		if bound != "" && bound != owner {
			return errors.New("this local profile library is linked to a different sync account")
		}
		current, err := readSyncProfiles(ctx, tx)
		if err != nil {
			return err
		}
		for id, p := range previous {
			if live, ok := current[id]; !ok || live != p {
				continue
			}
			if _, keep := merged[id]; !keep {
				if _, err := tx.ExecContext(ctx, `DELETE FROM bookmarks WHERE server_id=(SELECT id FROM servers WHERE sync_id=?)`, id); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM path_history WHERE server_id=(SELECT id FROM servers WHERE sync_id=?)`, id); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM servers WHERE sync_id=?`, id); err != nil {
					return err
				}
			}
		}
		changed := SyncProfiles{}
		for id, p := range merged {
			before, existed := previous[id]
			live, exists := current[id]
			if existed != exists || before != live || exists && live == p {
				continue
			}
			if err := writeSyncProfile(ctx, tx, id, p); err != nil {
				return err
			}
			changed[id] = p
		}
		for id, p := range changed {
			if _, err := tx.ExecContext(ctx, `UPDATE servers SET jump_server_id=(SELECT id FROM servers WHERE sync_id=?)
				WHERE sync_id=?`, p.Jump, id); err != nil {
				return err
			}
		}
		// Avoid cycles if a local jump relationship changed during network I/O.
		applied, err := readSyncProfiles(ctx, tx)
		if err != nil {
			return err
		}
		if err := ValidateSyncProfiles(applied); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE cloud_sync SET owner=?, baseline=?, session=? WHERE id=1`, owner, baseline, session)
		return err
	})
}

func writeSyncProfile(ctx context.Context, tx *sql.Tx, id string, p SyncProfile) error {
	var groupID sql.NullInt64
	if p.Group != "" {
		err := tx.QueryRowContext(ctx, `SELECT id FROM server_groups WHERE name=? ORDER BY id LIMIT 1`, p.Group).Scan(&groupID)
		if errors.Is(err, sql.ErrNoRows) {
			res, err := tx.ExecContext(ctx, `INSERT INTO server_groups(name,created_at) VALUES(?,?)`, p.Group, db.Now())
			if err != nil {
				return err
			}
			groupID.Int64, err = res.LastInsertId()
			if err != nil {
				return err
			}
			groupID.Valid = true
		} else if err != nil {
			return err
		}
	}
	sealed, err := vault.Seal([]byte(p.Password))
	if err != nil {
		return err
	}
	now := db.Now()
	_, err = tx.ExecContext(ctx, `INSERT INTO servers(sync_id,name,host,username,auth_method,password_enc,group_id,
		color,icon,notes,persist_session,startup_dir,term_type,port,keepalive_sec,sort,favorite,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(sync_id) DO UPDATE SET name=excluded.name, host=excluded.host, username=excluded.username,
		auth_method=excluded.auth_method, password_enc=excluded.password_enc, group_id=excluded.group_id,
		color=excluded.color, icon=excluded.icon, notes=excluded.notes, persist_session=excluded.persist_session,
		startup_dir=excluded.startup_dir, term_type=excluded.term_type, port=excluded.port,
		keepalive_sec=excluded.keepalive_sec, sort=excluded.sort, favorite=excluded.favorite, updated_at=excluded.updated_at`,
		id, p.Name, p.Host, p.Username, p.AuthMethod, sealed, groupID, p.Color, p.Icon, p.Notes, p.PersistSession, p.StartupDir,
		p.TermType, p.Port, p.KeepAliveSec, p.Sort, p.Favorite, now, now)
	return err
}

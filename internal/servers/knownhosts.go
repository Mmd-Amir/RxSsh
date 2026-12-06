package servers

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"

	"rxssh/internal/db"
	"rxssh/internal/sshx"
)

type KnownHost struct {
	ID          int64  `json:"id"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	KeyType     string `json:"keyType"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"publicKey"`
	AddedAt     int64  `json:"addedAt"`
	LastSeenAt  int64  `json:"lastSeenAt"`
}

// KnownHosts implements sshx.HostKeyStore on SQLite.
type KnownHosts struct{ db *db.DB }

func NewKnownHosts(d *db.DB) *KnownHosts { return &KnownHosts{db: d} }

func normHost(h string) string { return strings.ToLower(strings.Trim(strings.TrimSpace(h), "[]")) }

func (k *KnownHosts) Lookup(host string, port int) ([]sshx.KnownKey, error) {
	rows, err := k.db.Query(`SELECT host, port, key_type, fingerprint, public_key FROM known_hosts WHERE host=? AND port=?`, normHost(host), port)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []sshx.KnownKey
	for rows.Next() {
		var kk sshx.KnownKey
		if err := rows.Scan(&kk.Host, &kk.Port, &kk.KeyType, &kk.Fingerprint, &kk.PublicKey); err != nil {
			return nil, err
		}
		out = append(out, kk)
	}
	return out, rows.Err()
}

func (k *KnownHosts) Add(kk sshx.KnownKey) error {
	now := db.Now()
	_, err := k.db.Exec(`INSERT INTO known_hosts(host, port, key_type, fingerprint, public_key, added_at, last_seen_at) VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(host, port, key_type) DO UPDATE SET fingerprint=excluded.fingerprint, public_key=excluded.public_key, added_at=excluded.added_at, last_seen_at=excluded.last_seen_at`,
		normHost(kk.Host), kk.Port, kk.KeyType, kk.Fingerprint, kk.PublicKey, now, now)
	return err
}

func (k *KnownHosts) Touch(host string, port int, keyType string) {
	_, _ = k.db.Exec(`UPDATE known_hosts SET last_seen_at=? WHERE host=? AND port=? AND key_type=?`, db.Now(), normHost(host), port, keyType)
}

func (k *KnownHosts) List(ctx context.Context) ([]KnownHost, error) {
	rows, err := k.db.QueryContext(ctx, `SELECT id, host, port, key_type, fingerprint, public_key, added_at, last_seen_at FROM known_hosts ORDER BY host, port`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KnownHost{}
	for rows.Next() {
		var h KnownHost
		if err := rows.Scan(&h.ID, &h.Host, &h.Port, &h.KeyType, &h.Fingerprint, &h.PublicKey, &h.AddedAt, &h.LastSeenAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (k *KnownHosts) Get(ctx context.Context, id int64) (KnownHost, error) {
	var h KnownHost
	err := k.db.QueryRowContext(ctx, `SELECT id, host, port, key_type, fingerprint, public_key, added_at, last_seen_at FROM known_hosts WHERE id=?`, id).
		Scan(&h.ID, &h.Host, &h.Port, &h.KeyType, &h.Fingerprint, &h.PublicKey, &h.AddedAt, &h.LastSeenAt)
	return h, err
}

func (k *KnownHosts) Delete(ctx context.Context, id int64) error {
	_, err := k.db.ExecContext(ctx, `DELETE FROM known_hosts WHERE id=?`, id)
	return err
}

// ImportOpenSSH reads ~/.ssh/known_hosts (plain host entries only; hashed
// entries cannot be mapped back to a host name and are skipped).
func (k *KnownHosts) ImportOpenSSH(path string) (int, error) {
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return 0, err
		}
		path = filepath.Join(home, ".ssh", "known_hosts")
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	count := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "|") || strings.HasPrefix(line, "@") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.Join(fields[1:], " ")))
		if err != nil {
			continue
		}
		for _, h := range strings.Split(fields[0], ",") {
			host, port := h, 22
			if strings.HasPrefix(h, "[") {
				if i := strings.Index(h, "]:"); i > 0 {
					host = h[1:i]
					if p, err := strconv.Atoi(h[i+2:]); err == nil {
						port = p
					}
				}
			}
			if strings.ContainsAny(host, "*?!") {
				continue
			}
			if err := k.Add(sshx.KnownKey{Host: host, Port: port, KeyType: pub.Type(), Fingerprint: ssh.FingerprintSHA256(pub), PublicKey: sshx.AuthorizedLine(pub)}); err == nil {
				count++
			}
		}
	}
	return count, sc.Err()
}

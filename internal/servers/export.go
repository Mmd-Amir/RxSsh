package servers

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"rxssh/internal/errs"
	"rxssh/internal/vault"
)

// Export format. Secrets are excluded unless the user explicitly asks to
// include them, in which case they are encrypted with a passphrase the user
// chooses (DPAPI blobs would be useless on another machine).
type exportFile struct {
	Format    string           `json:"format"`
	Version   int              `json:"version"`
	CreatedAt string           `json:"createdAt"`
	Groups    []Group          `json:"groups"`
	Servers   []exportServer   `json:"servers"`
	Secrets   string           `json:"secrets,omitempty"` // base64(AES-GCM(json map[id]secretSet))
}

type exportServer struct {
	Server
	JumpRef  int64 `json:"jumpRef"`
	GroupRef int64 `json:"groupRef"`
}

type secretSet struct {
	Password   string `json:"password,omitempty"`
	PrivateKey string `json:"privateKey,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
}

// Export writes servers (optionally a subset) to path.
func (st *Store) Export(ctx context.Context, path string, ids []int64, includeSecrets bool, passphrase string) (int, error) {
	all, err := st.List(ctx)
	if err != nil {
		return 0, err
	}
	want := map[int64]bool{}
	for _, id := range ids {
		want[id] = true
	}
	groups, err := st.Groups(ctx)
	if err != nil {
		return 0, err
	}
	out := exportFile{Format: "rxssh-servers", Version: 1, CreatedAt: time.Now().UTC().Format(time.RFC3339), Groups: groups}
	secrets := map[string]secretSet{}
	for _, s := range all {
		if len(want) > 0 && !want[s.ID] {
			continue
		}
		es := exportServer{Server: s, JumpRef: s.JumpServerID, GroupRef: s.GroupID}
		es.HasPassword, es.HasPrivateKey, es.HasPassphrase = false, false, false
		out.Servers = append(out.Servers, es)
		if includeSecrets {
			pw, pk, pp, err := st.Secrets(ctx, s.ID)
			if err != nil {
				return 0, err
			}
			if len(pw)+len(pk)+len(pp) > 0 {
				secrets[strconv.FormatInt(s.ID, 10)] = secretSet{Password: string(pw), PrivateKey: string(pk), Passphrase: string(pp)}
			}
			vault.Wipe(pw)
			vault.Wipe(pk)
			vault.Wipe(pp)
		}
	}
	if includeSecrets && len(secrets) > 0 {
		if len(passphrase) < 8 {
			return 0, errs.New(errs.CodeInvalid, "export passphrase must be at least 8 characters").WithParam("field", "passphrase")
		}
		raw, _ := json.Marshal(secrets)
		enc, err := vault.EncryptWithPassphrase(raw, passphrase)
		vault.Wipe(raw)
		if err != nil {
			return 0, err
		}
		out.Secrets = base64.StdEncoding.EncodeToString(enc)
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return 0, err
	}
	return len(out.Servers), os.WriteFile(path, b, 0o600)
}

// Import reads an export file and adds its servers (never overwrites).
func (st *Store) Import(ctx context.Context, path, passphrase string) (int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var in exportFile
	if err := json.Unmarshal(b, &in); err != nil || in.Format != "rxssh-servers" {
		return 0, errs.New(errs.CodeInvalid, "not an RX SSH server export file")
	}
	secrets := map[string]secretSet{}
	if in.Secrets != "" {
		if passphrase == "" {
			return 0, errs.New(errs.CodeSecretMissing, "this file contains encrypted secrets; enter the export passphrase").WithParam("field", "passphrase")
		}
		enc, err := base64.StdEncoding.DecodeString(in.Secrets)
		if err != nil {
			return 0, errs.Wrap(errs.CodeInvalid, err)
		}
		raw, err := vault.DecryptWithPassphrase(enc, passphrase)
		if err != nil {
			return 0, errs.New(errs.CodeDecryptFailed, "wrong passphrase or damaged file")
		}
		_ = json.Unmarshal(raw, &secrets)
		vault.Wipe(raw)
	}
	groupMap := map[int64]int64{}
	existing, _ := st.Groups(ctx)
	for _, g := range in.Groups {
		var found int64
		for _, e := range existing {
			if strings.EqualFold(e.Name, g.Name) {
				found = e.ID
			}
		}
		if found == 0 {
			ng, err := st.SaveGroup(ctx, Group{Name: g.Name, Color: g.Color, Sort: g.Sort})
			if err != nil {
				continue
			}
			found = ng.ID
		}
		groupMap[g.ID] = found
	}
	idMap := map[int64]int64{}
	count := 0
	for _, s := range in.Servers {
		oldID := s.ID
		input := ServerInput{Server: s.Server}
		input.ID = 0
		input.JumpServerID = 0
		input.GroupID = groupMap[s.GroupRef]
		if sec, ok := secrets[strconv.FormatInt(oldID, 10)]; ok {
			if sec.Password != "" {
				input.Password = SecretInput{Action: "set", Value: sec.Password}
			}
			if sec.PrivateKey != "" {
				input.PrivateKey = SecretInput{Action: "set", Value: sec.PrivateKey}
			}
			if sec.Passphrase != "" {
				input.Passphrase = SecretInput{Action: "set", Value: sec.Passphrase}
			}
		}
		saved, err := st.Save(ctx, input)
		if err != nil {
			continue
		}
		idMap[oldID] = saved.ID
		count++
	}
	// Second pass: restore jump host links inside the imported set.
	for _, s := range in.Servers {
		if s.JumpRef == 0 {
			continue
		}
		newID, ok1 := idMap[s.ID]
		jumpID, ok2 := idMap[s.JumpRef]
		if ok1 && ok2 {
			_, _ = st.db.ExecContext(ctx, `UPDATE servers SET jump_server_id=? WHERE id=?`, jumpID, newID)
		}
	}
	return count, nil
}

// ImportSSHConfig imports Host blocks from an OpenSSH config file.
func (st *Store) ImportSSHConfig(ctx context.Context, path string) (int, error) {
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return 0, err
		}
		path = filepath.Join(home, ".ssh", "config")
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	type block struct {
		alias, host, user, key, jump string
		port                         int
	}
	var blocks []*block
	var cur *block
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, " ")
		if !ok {
			key, val, ok = strings.Cut(line, "=")
			if !ok {
				continue
			}
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.Trim(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(val), "=")), `"`)
		switch key {
		case "host":
			cur = nil
			if val == "" || strings.ContainsAny(val, "*?!") {
				continue
			}
			cur = &block{alias: strings.Fields(val)[0], port: 22}
			blocks = append(blocks, cur)
		case "match":
			cur = nil
		case "hostname":
			if cur != nil {
				cur.host = val
			}
		case "user":
			if cur != nil {
				cur.user = val
			}
		case "port":
			if cur != nil {
				if p, err := strconv.Atoi(val); err == nil {
					cur.port = p
				}
			}
		case "identityfile":
			if cur != nil {
				if strings.HasPrefix(val, "~") {
					home, _ := os.UserHomeDir()
					val = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(val, "~/"), "~\\"))
				}
				cur.key = val
			}
		case "proxyjump":
			if cur != nil {
				cur.jump = strings.Split(val, ",")[0]
			}
		}
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	ids := map[string]int64{}
	count := 0
	for _, b := range blocks {
		host := b.host
		if host == "" {
			host = b.alias
		}
		in := ServerInput{Server: Server{Name: b.alias, Host: host, Port: b.port, Username: b.user, KeyPath: b.key, AuthMethod: "auto", Icon: "server"}}
		if b.key != "" {
			in.AuthMethod = "key"
		}
		s, err := st.Save(ctx, in)
		if err != nil {
			continue
		}
		ids[b.alias] = s.ID
		count++
	}
	for _, b := range blocks {
		if b.jump == "" {
			continue
		}
		alias := b.jump
		if i := strings.LastIndex(alias, "@"); i >= 0 {
			alias = alias[i+1:]
		}
		alias, _, _ = strings.Cut(alias, ":")
		if jid, ok := ids[alias]; ok {
			if sid, ok := ids[b.alias]; ok && sid != jid {
				_, _ = st.db.ExecContext(ctx, `UPDATE servers SET jump_server_id=? WHERE id=?`, jid, sid)
			}
		}
	}
	return count, nil
}


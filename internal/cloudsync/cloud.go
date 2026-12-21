// Package cloudsync synchronizes encrypted SSH profiles through Supabase.
package cloudsync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"rxssh/internal/db"
	"rxssh/internal/servers"
	"rxssh/internal/vault"
)

const vaultPath = "/rest/v1/rxssh_vaults"
const maxPayload = 16 << 20

type Service struct {
	db      *db.DB
	servers *servers.Store
	mu      sync.Mutex
	http    *http.Client
}

func New(d *db.DB, s *servers.Store) *Service {
	return &Service{db: d, servers: s, http: &http.Client{
		Timeout:       25 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type account struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type session struct {
	Access    string  `json:"access_token"`
	Refresh   string  `json:"refresh_token"`
	ExpiresIn int64   `json:"expires_in"`
	ExpiresAt int64   `json:"expires_at"`
	User      account `json:"user"`
	Phrase    string  `json:"phrase,omitempty"`
}

type Status struct {
	Email          string `json:"email"`
	Unlocked       bool   `json:"unlocked"`
	ProjectURL     string `json:"projectUrl"`
	PublishableKey string `json:"publishableKey"`
}

type Result struct {
	Profiles  int      `json:"profiles"`
	Conflicts []string `json:"conflicts,omitempty"`
}

func (s *Service) State(ctx context.Context) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state(ctx)
}

func (s *Service) state(ctx context.Context) (Status, error) {
	var out Status
	if err := s.db.QueryRowContext(ctx, `SELECT project_url,publishable_key FROM cloud_sync WHERE id=1`).Scan(&out.ProjectURL, &out.PublishableKey); err != nil {
		return out, err
	}
	_, sess, _, err := s.load(ctx)
	out.Email, out.Unlocked = sess.User.Email, sess.Phrase != ""
	return out, err
}

var publicKeyPattern = regexp.MustCompile(`^sb_publishable_[A-Za-z0-9_-]{16,160}$`)
var hostPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?\.[a-z][a-z0-9-]*$`)

func (s *Service) Configure(ctx context.Context, projectURL, key string) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	project, err := url.Parse(strings.TrimSpace(projectURL))
	if err != nil || project.Scheme != "https" || project.User != nil || project.Port() != "" ||
		project.Path != "" && project.Path != "/" || project.RawQuery != "" || project.Fragment != "" ||
		!hostPattern.MatchString(strings.ToLower(project.Hostname())) || net.ParseIP(project.Hostname()) != nil {
		return Status{}, errors.New("enter an HTTPS Supabase project URL without a path")
	}
	key = strings.TrimSpace(key)
	if !publicKeyPattern.MatchString(key) {
		return Status{}, errors.New("enter the project's sb_publishable_ key")
	}
	destination := "https://" + strings.ToLower(project.Hostname())
	// Switching projects starts a fresh sync baseline for this local library.
	res, err := s.db.ExecContext(ctx, `UPDATE cloud_sync SET
		owner=CASE WHEN project_url=? THEN owner ELSE '' END,
		baseline=CASE WHEN project_url=? THEN baseline ELSE NULL END,
		project_url=?,publishable_key=?
		WHERE id=1 AND session IS NULL`, destination, destination, destination, key)
	if err != nil {
		return Status{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return Status{}, errors.New("sign out before changing the Supabase project")
	}
	return s.state(ctx)
}

func (s *Service) SignUp(ctx context.Context, email, password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := validateCredentials(email, password); err != nil {
		return err
	}
	return s.request(ctx, http.MethodPost, "/auth/v1/signup", "", authFields(email, password), nil)
}

func (s *Service) SignIn(ctx context.Context, email, password string) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := validateCredentials(email, password); err != nil {
		return Status{}, err
	}
	owner, old, _, err := s.load(ctx)
	if err != nil {
		return Status{}, err
	}
	sess, err := s.authenticate(ctx, "password", authFields(email, password))
	if err != nil {
		return Status{}, err
	}
	if owner != "" && owner != sess.User.ID {
		return Status{}, errors.New("this local profile library is linked to a different sync account")
	}
	if old.User.ID == sess.User.ID {
		sess.Phrase = old.Phrase
	}
	if err := s.saveSession(ctx, sess); err != nil {
		return Status{}, err
	}
	return s.state(ctx)
}

func (s *Service) SignOut(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `UPDATE cloud_sync SET session=NULL WHERE id=1`)
	return err
}

func authFields(email, password string) map[string]string {
	return map[string]string{"email": strings.TrimSpace(email), "password": password}
}

func validateCredentials(email, password string) error {
	if !strings.Contains(email, "@") || len(email) > 320 || password == "" || len(password) > 1024 {
		return errors.New("enter an email address and account password")
	}
	return nil
}

func (s *Service) authenticate(ctx context.Context, grant string, input map[string]string) (session, error) {
	var sess session
	err := s.request(ctx, http.MethodPost, "/auth/v1/token?grant_type="+grant, "", input, &sess)
	if err != nil {
		return session{}, err
	}
	if sess.User.ID == "" || sess.User.Email == "" || sess.Access == "" || sess.Refresh == "" {
		return session{}, errors.New("Supabase returned an incomplete session")
	}
	if sess.ExpiresAt == 0 {
		sess.ExpiresAt = time.Now().Unix() + sess.ExpiresIn
	}
	return sess, nil
}

func (s *Service) saveSession(ctx context.Context, sess session) error {
	sealed, err := sealJSON(sess)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE cloud_sync SET session=? WHERE id=1`, sealed)
	return err
}

func (s *Service) load(ctx context.Context) (string, session, baseline, error) {
	var owner string
	var sess session
	var base baseline
	var sessionBytes, baselineBytes []byte
	err := s.db.QueryRowContext(ctx, `SELECT owner,session,baseline FROM cloud_sync WHERE id=1`).Scan(&owner, &sessionBytes, &baselineBytes)
	if err != nil {
		return "", sess, nil, err
	}
	if err := openJSON(sessionBytes, &sess); err != nil {
		return "", session{}, nil, errors.New("could not open the saved sync session")
	}
	if err := openJSON(baselineBytes, &base); err != nil {
		return "", session{}, nil, errors.New("could not open the local sync history")
	}
	return owner, sess, base, nil
}

type cloudRow struct {
	Owner    string `json:"owner"`
	Revision int64  `json:"revision"`
	Payload  []byte `json:"payload"`
}

type document struct {
	Version  int                  `json:"version"`
	Owner    string               `json:"owner"`
	Profiles servers.SyncProfiles `json:"profiles"`
}

func (s *Service) Sync(ctx context.Context, phrase, resolution string) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if resolution != "" && resolution != "local" && resolution != "cloud" {
		return Result{}, errors.New("invalid sync conflict resolution")
	}
	owner, sess, base, err := s.load(ctx)
	if err != nil {
		return Result{}, err
	}
	if sess.User.ID == "" || owner != "" && owner != sess.User.ID {
		return Result{}, errors.New("sign in to your sync account first")
	}
	if phrase == "" {
		phrase = sess.Phrase
	}
	if utf8.RuneCountInString(phrase) < 12 || len(phrase) > 1024 || strings.TrimSpace(phrase) == "" {
		return Result{}, errors.New("enter a sync passphrase of at least 12 characters")
	}
	if sess.ExpiresAt <= time.Now().Unix()+60 {
		fresh, err := s.authenticate(ctx, "refresh_token", map[string]string{"refresh_token": sess.Refresh})
		if err != nil {
			return Result{}, err
		}
		if fresh.User.ID != sess.User.ID {
			return Result{}, errors.New("unexpected sync account")
		}
		fresh.Phrase = sess.Phrase
		sess = fresh
		if err := s.saveSession(ctx, sess); err != nil {
			return Result{}, err
		}
	}
	local, err := s.servers.SyncProfiles(ctx)
	if err != nil {
		return Result{}, err
	}
	path := vaultPath + "?owner=eq." + sess.User.ID
	var rows []cloudRow
	if err := s.request(ctx, http.MethodGet, path, sess.Access, nil, &rows); err != nil {
		return Result{}, err
	}
	cloud := servers.SyncProfiles{}
	var revision int64
	if len(rows) > 0 {
		row := rows[0]
		if row.Owner != sess.User.ID || row.Revision < 1 {
			return Result{}, errors.New("invalid cloud vault")
		}
		plain, err := vault.DecryptWithPassphrase(row.Payload, phrase)
		if err != nil {
			return Result{}, errors.New("incorrect sync passphrase or damaged cloud vault")
		}
		defer vault.Wipe(plain)
		var doc document
		if err := json.Unmarshal(plain, &doc); err != nil || doc.Version != 1 || doc.Owner != sess.User.ID {
			return Result{}, errors.New("invalid or unsupported cloud vault")
		}
		if err := servers.ValidateSyncProfiles(doc.Profiles); err != nil {
			return Result{}, err
		}
		cloud, revision = doc.Profiles, row.Revision
	} else if base != nil {
		return Result{}, errors.New("the cloud vault is missing; restore it before syncing")
	}
	merged, conflicts := merge(local, cloud, base, resolution)
	if len(conflicts) > 0 {
		return Result{Conflicts: conflicts}, nil
	}
	if err := servers.ValidateSyncProfiles(merged); err != nil {
		return Result{}, err
	}
	newBase, err := sealJSON(fingerprints(merged))
	if err != nil {
		return Result{}, err
	}
	sess.Phrase = phrase
	savedSession, err := sealJSON(sess)
	if err != nil {
		return Result{}, err
	}
	if revision == 0 || !sameProfiles(cloud, merged) {
		plain, err := json.Marshal(document{Version: 1, Owner: sess.User.ID, Profiles: merged})
		if err != nil {
			return Result{}, err
		}
		defer vault.Wipe(plain)
		ciphertext, err := vault.EncryptWithPassphrase(plain, phrase)
		if err != nil {
			return Result{}, err
		}
		if len(ciphertext) > maxPayload/2 {
			return Result{}, errors.New("the encrypted profile library is too large")
		}
		row := cloudRow{Owner: sess.User.ID, Revision: revision + 1, Payload: ciphertext}
		method, writePath := http.MethodPost, vaultPath
		if revision != 0 {
			method, writePath = http.MethodPatch, fmt.Sprintf("%s&revision=eq.%d", path, revision)
		}
		var saved []struct {
			Revision int64 `json:"revision"`
		}
		if err := s.request(ctx, method, writePath, sess.Access, row, &saved); err != nil {
			return Result{}, err
		}
		if len(saved) != 1 || saved[0].Revision != row.Revision {
			return Result{}, errors.New("another device synced just now; try again")
		}
	}
	if err := s.servers.ApplySync(ctx, sess.User.ID, local, merged, newBase, savedSession); err != nil {
		return Result{}, err
	}
	return Result{Profiles: len(merged)}, nil
}

func sealJSON(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	defer vault.Wipe(raw)
	return vault.Seal(raw)
}

func openJSON(sealed []byte, dest any) error {
	if len(sealed) == 0 {
		return nil
	}
	plain, err := vault.Open(sealed)
	if err != nil {
		return err
	}
	defer vault.Wipe(plain)
	return json.Unmarshal(plain, dest)
}

type baseline map[string]string

func digest(p servers.SyncProfile) string {
	raw, _ := json.Marshal(p)
	defer vault.Wipe(raw)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func fingerprints(profiles servers.SyncProfiles) baseline {
	out := make(baseline, len(profiles))
	for id, p := range profiles {
		out[id] = digest(p)
	}
	return out
}

func sameProfiles(a, b servers.SyncProfiles) bool {
	if len(a) != len(b) {
		return false
	}
	for id, p := range a {
		if q, exists := b[id]; !exists || p != q {
			return false
		}
	}
	return true
}

func (s *Service) request(ctx context.Context, method, path, access string, input, output any) error {
	var projectURL, key string
	if err := s.db.QueryRowContext(ctx, `SELECT project_url,publishable_key FROM cloud_sync WHERE id=1`).Scan(&projectURL, &key); err != nil {
		return err
	}
	if projectURL == "" || key == "" {
		return errors.New("configure your Supabase project first")
	}
	var body io.Reader
	if input != nil {
		raw, err := json.Marshal(input)
		if err != nil {
			return err
		}
		defer vault.Wipe(raw)
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, projectURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("apikey", key)
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.HasPrefix(path, vaultPath) && input != nil {
		req.Header.Set("Prefer", "return=representation")
	}
	res, err := s.http.Do(req)
	if err != nil {
		return fmt.Errorf("could not connect to Supabase: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxPayload+1))
	if err != nil {
		return err
	}
	defer vault.Wipe(raw)
	if len(raw) > maxPayload {
		return errors.New("cloud response is too large")
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		if output != nil {
			return json.Unmarshal(raw, output)
		}
		return nil
	}
	var response struct {
		Code      string `json:"code"`
		ErrorCode string `json:"error_code"`
	}
	_ = json.Unmarshal(raw, &response)
	switch response.Code {
	case "PGRST205", "42P01", "42501":
		return errors.New("the Supabase sync table or its permissions are not configured")
	case "23505":
		return errors.New("another device synced just now; try again")
	}
	switch response.ErrorCode {
	case "email_not_confirmed":
		return errors.New("confirm your email before signing in")
	case "invalid_credentials":
		return errors.New("incorrect email or account password")
	case "refresh_token_not_found", "refresh_token_already_used", "session_not_found":
		return errors.New("your session expired; sign in again")
	case "weak_password":
		return errors.New("choose a stronger account password")
	case "email_address_not_authorized", "over_email_send_rate_limit":
		return errors.New("Supabase could not send the signup email; check your project's email settings")
	}
	return fmt.Errorf("Supabase request failed (HTTP %d)", res.StatusCode)
}

package cloudsync

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"rxssh/internal/db"
	"rxssh/internal/servers"
	"rxssh/internal/vault"
)

func TestConfigureUserProject(t *testing.T) {
	ctx := context.Background()
	d, err := db.Open(filepath.Join(t.TempDir(), "rxssh.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	svc := New(d, servers.NewStore(d))
	const key = "sb_publishable_test_key_for_local_example"
	if status, err := svc.State(ctx); err != nil || status.ProjectURL != "" || status.PublishableKey != "" {
		t.Fatal("new installations must begin without a project")
	}
	if _, err := svc.Configure(ctx, "http://first.supabase.co", key); err == nil {
		t.Fatal("HTTP project accepted")
	}
	if _, err := svc.Configure(ctx, "https://first.supabase.co", "sb_secret_test_key_for_local_example"); err == nil {
		t.Fatal("secret key accepted")
	}
	if status, err := svc.Configure(ctx, " https://first.supabase.co/ ", key); err != nil || status.ProjectURL != "https://first.supabase.co" {
		t.Fatalf("project setup failed: %v", err)
	}
	if _, err := d.Exec(`UPDATE cloud_sync SET owner='previous-user',baseline=x'0102' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Configure(ctx, "https://second.supabase.co", key); err != nil {
		t.Fatal(err)
	}
	if owner, _, base, err := svc.load(ctx); err != nil || owner != "" || base != nil {
		t.Fatal("previous project state carried over to a different project")
	}
}

func TestSyncAcrossDevices(t *testing.T) {
	ctx := context.Background()
	const owner = "7dd70297-794e-499e-86aa-41c408dc88f1"
	const phrase = "a local test passphrase with several words"
	var cloud cloudRow
	api := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("apikey") != "sb_publishable_test_key_for_local_example" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/auth/v1/token" {
			_ = json.NewEncoder(w).Encode(session{
				User:   account{ID: owner, Email: "sync@example.test"},
				Access: "test-token", Refresh: "test-refresh", ExpiresIn: 3600,
			})
			return
		}
		if r.URL.Path != vaultPath || r.Header.Get("Authorization") != "Bearer test-token" {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet:
			if cloud.Revision == 0 {
				_, _ = w.Write([]byte("[]"))
			} else {
				_ = json.NewEncoder(w).Encode([]cloudRow{cloud})
			}
		case http.MethodPost, http.MethodPatch:
			if r.Method == http.MethodPost && cloud.Revision != 0 ||
				r.Method == http.MethodPatch && r.URL.Query().Get("revision") != "eq."+strconv.FormatInt(cloud.Revision, 10) {
				_, _ = w.Write([]byte("[]"))
				return
			}
			var next cloudRow
			if err := json.NewDecoder(r.Body).Decode(&next); err != nil || next.Owner != owner || next.Revision != cloud.Revision+1 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			cloud = next
			_ = json.NewEncoder(w).Encode([]cloudRow{cloud})
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer api.Close()

	// Platforms without DPAPI need the same kind of device key Android supplies.
	initTestVault(t)
	makeDevice := func() (*Service, *servers.Store) {
		t.Helper()
		d, err := db.Open(filepath.Join(t.TempDir(), "rxssh.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Close() })
		store := servers.NewStore(d)
		svc := New(d, store)
		svc.http = api.Client()
		if _, err := d.Exec(`UPDATE cloud_sync SET project_url=?,publishable_key=? WHERE id=1`, api.URL, "sb_publishable_test_key_for_local_example"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SignIn(ctx, "sync@example.test", "test account password"); err != nil {
			t.Fatal(err)
		}
		return svc, store
	}
	a, first := makeDevice()
	b, second := makeDevice()
	profile, err := first.Save(ctx, servers.ServerInput{
		Server:   servers.Server{Name: "Test SSH", Host: "host.example.test", Username: "ssh", Port: 2222, AuthMethod: "password"},
		Password: servers.SecretInput{Action: "set", Value: "original-ssh-password"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Sync(ctx, phrase, ""); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(cloud.Payload, []byte("original-ssh-password")) || bytes.Contains(cloud.Payload, []byte(profile.Host)) {
		t.Fatal("cloud payload contains decrypted profile data")
	}
	if _, err := b.Sync(ctx, "a deliberately wrong passphrase", ""); err == nil {
		t.Fatal("incorrect passphrase was accepted")
	}
	if _, err := b.Sync(ctx, phrase, ""); err != nil {
		t.Fatal(err)
	}
	list, err := second.List(ctx)
	if err != nil || len(list) != 1 || list[0].Host != profile.Host || !list[0].HasPassword {
		t.Fatalf("profile not installed on second device: %v", err)
	}
	if err := first.SavePassword(profile.ID, []byte("first-ssh-password")); err != nil {
		t.Fatal(err)
	}
	if err := second.SavePassword(list[0].ID, []byte("second-ssh-password")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Sync(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	if r, err := b.Sync(ctx, "", ""); err != nil || len(r.Conflicts) != 1 {
		t.Fatalf("expected exactly one conflict: %v, %v", r, err)
	}
	if _, err := b.Sync(ctx, "", "cloud"); err != nil {
		t.Fatal(err)
	}
	pw, _, _, err := second.Secrets(ctx, list[0].ID)
	defer vault.Wipe(pw)
	if err != nil || string(pw) != "first-ssh-password" {
		t.Fatal("updated SSH password was not downloaded")
	}
	if err := second.Delete(ctx, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Sync(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Sync(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	if remaining, err := first.List(ctx); err != nil || len(remaining) != 0 {
		t.Fatalf("profile deletion did not sync: %v", err)
	}
	if err := a.SignOut(ctx); err != nil {
		t.Fatal(err)
	}
	if status, err := a.State(ctx); err != nil || status.Email != "" || status.Unlocked || status.ProjectURL != api.URL {
		t.Fatal("sign-out did not clear the session while keeping project settings")
	}
}

// Package commands is the command manager for saved snippets. It stores
// snippets with categories, favorites and pins, renders {{variables}},
// flags destructive commands for confirmation and records which saved
// snippet was sent where. It never records the shell's own history or any
// typed terminal input.
package commands

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"time"

	"rxssh/internal/db"
	"rxssh/internal/errs"
)

type Command struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Body        string     `json:"body"`
	CategoryID  int64      `json:"categoryId"`
	Favorite    bool       `json:"favorite"`
	Pinned      bool       `json:"pinned"`
	Confirm     bool       `json:"confirm"`
	RunCount    int        `json:"runCount"`
	LastRunAt   int64      `json:"lastRunAt"`
	Variables   []Variable `json:"variables"`
	Dangerous   []string   `json:"dangerous"`
}

type Variable struct {
	Name    string `json:"name"`
	Default string `json:"default"`
}

type Category struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Sort  int    `json:"sort"`
}

type Run struct {
	ID         int64  `json:"id"`
	CommandID  int64  `json:"commandId"`
	Name       string `json:"name"`
	ServerID   int64  `json:"serverId"`
	ServerName string `json:"serverName"`
	Rendered   string `json:"rendered"`
	Executed   bool   `json:"executed"`
	At         int64  `json:"at"`
}

type Store struct{ db *db.DB }

func NewStore(d *db.DB) *Store { return &Store{db: d} }

var varRe = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*(?::([^}]*))?\}\}`)

// Variables extracts {{name}} / {{name:default}} placeholders in order.
func Variables(body string) []Variable {
	seen := map[string]bool{}
	out := []Variable{}
	for _, m := range varRe.FindAllStringSubmatch(body, -1) {
		if seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		out = append(out, Variable{Name: m[1], Default: m[2]})
	}
	return out
}

// Render substitutes variables. Values are inserted verbatim: the user is
// typing into their own shell, exactly as if pasted.
func Render(body string, values map[string]string) string {
	return varRe.ReplaceAllStringFunc(body, func(s string) string {
		m := varRe.FindStringSubmatch(s)
		if v, ok := values[m[1]]; ok {
			return v
		}
		return m[2]
	})
}

var dangerPatterns = []struct {
	re   *regexp.Regexp
	code string
}{
	{regexp.MustCompile(`\brm\s+(-[a-zA-Z]*[rf][a-zA-Z]*\s+)+`), "rm_recursive"},
	{regexp.MustCompile(`\bmkfs(\.\w+)?\b`), "mkfs"},
	{regexp.MustCompile(`\bdd\b[^\n]*\bof=/dev/`), "dd_device"},
	{regexp.MustCompile(`>\s*/dev/(sd|nvme|vd|hd|xvd)`), "write_device"},
	{regexp.MustCompile(`\b(shutdown|poweroff|halt|reboot|init\s+[06])\b`), "power"},
	{regexp.MustCompile(`:\(\)\s*\{\s*:\|:&\s*\};:`), "fork_bomb"},
	{regexp.MustCompile(`\bchmod\s+(-R\s+)?[0-7]*777\s+/(\s|$)`), "chmod_root"},
	{regexp.MustCompile(`\bchown\s+-R\b[^\n]*\s/(\s|$)`), "chown_root"},
	{regexp.MustCompile(`\b(iptables|ip6tables)\s+-F\b|\bnft\s+flush\b|\bufw\s+(disable|reset)\b`), "firewall_flush"},
	{regexp.MustCompile(`(?i)\bdrop\s+(database|table|schema)\b|\btruncate\s+table\b`), "sql_drop"},
	{regexp.MustCompile(`\bsystemctl\s+(stop|disable|mask)\s+(ssh|sshd)\b`), "stop_ssh"},
	{regexp.MustCompile(`\bkill(all)?\s+-9\s+(-1|1)\b`), "kill_all"},
	{regexp.MustCompile(`\b(wipefs|shred|fdisk|parted|sgdisk)\b`), "disk_tool"},
	{regexp.MustCompile(`\bgit\s+(push\s+[^\n]*--force|reset\s+--hard|clean\s+-[a-z]*f)`), "git_destructive"},
	{regexp.MustCompile(`\bdocker\s+(system\s+prune|volume\s+(rm|prune))`), "docker_prune"},
	{regexp.MustCompile(`\bcrontab\s+-r\b`), "crontab_remove"},
	{regexp.MustCompile(`\bmv\s+[^\n]*\s/dev/null\b`), "move_null"},
}

// Dangerous returns the reasons a command looks destructive.
func Dangerous(text string) []string {
	out := []string{}
	for _, p := range dangerPatterns {
		if p.re.MatchString(text) {
			out = append(out, p.code)
		}
	}
	return out
}

func (s *Store) decorate(c *Command) {
	c.Variables = Variables(c.Body)
	c.Dangerous = Dangerous(c.Body)
}

func (s *Store) List(ctx context.Context) ([]Command, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, description, body, COALESCE(category_id,0), favorite, pinned, confirm, run_count, last_run_at
		FROM commands ORDER BY pinned DESC, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Command{}
	for rows.Next() {
		var c Command
		if err := rows.Scan(&c.ID, &c.Name, &c.Description, &c.Body, &c.CategoryID, &c.Favorite, &c.Pinned, &c.Confirm, &c.RunCount, &c.LastRunAt); err != nil {
			return nil, err
		}
		s.decorate(&c)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Get(ctx context.Context, id int64) (Command, error) {
	var c Command
	err := s.db.QueryRowContext(ctx, `SELECT id, name, description, body, COALESCE(category_id,0), favorite, pinned, confirm, run_count, last_run_at FROM commands WHERE id=?`, id).
		Scan(&c.ID, &c.Name, &c.Description, &c.Body, &c.CategoryID, &c.Favorite, &c.Pinned, &c.Confirm, &c.RunCount, &c.LastRunAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, errs.New(errs.CodeNotFound, "command not found")
	}
	s.decorate(&c)
	return c, err
}

func (s *Store) Save(ctx context.Context, c Command) (Command, error) {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" || len(c.Name) > 200 {
		return c, errs.New(errs.CodeInvalid, "name is required").WithParam("field", "name")
	}
	if strings.TrimSpace(c.Body) == "" || len(c.Body) > 100000 {
		return c, errs.New(errs.CodeInvalid, "command is required").WithParam("field", "body")
	}
	var cat any
	if c.CategoryID != 0 {
		cat = c.CategoryID
	}
	now := db.Now()
	if c.ID == 0 {
		res, err := s.db.ExecContext(ctx, `INSERT INTO commands(name, description, body, category_id, favorite, pinned, confirm, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
			c.Name, c.Description, c.Body, cat, c.Favorite, c.Pinned, c.Confirm, now, now)
		if err != nil {
			return c, err
		}
		c.ID, _ = res.LastInsertId()
	} else {
		if _, err := s.db.ExecContext(ctx, `UPDATE commands SET name=?, description=?, body=?, category_id=?, favorite=?, pinned=?, confirm=?, updated_at=? WHERE id=?`,
			c.Name, c.Description, c.Body, cat, c.Favorite, c.Pinned, c.Confirm, now, c.ID); err != nil {
			return c, err
		}
	}
	return s.Get(ctx, c.ID)
}

func (s *Store) Delete(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM commands WHERE id=?`, id)
	return err
}

func (s *Store) Duplicate(ctx context.Context, id int64, suffix string) (Command, error) {
	c, err := s.Get(ctx, id)
	if err != nil {
		return c, err
	}
	c.ID = 0
	c.Name += suffix
	c.Pinned = false
	return s.Save(ctx, c)
}

func (s *Store) SetFlags(ctx context.Context, id int64, favorite, pinned bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE commands SET favorite=?, pinned=?, updated_at=? WHERE id=?`, favorite, pinned, db.Now(), id)
	return err
}

// Categories

func (s *Store) Categories(ctx context.Context) ([]Category, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, color, sort FROM command_categories ORDER BY sort, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Color, &c.Sort); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) SaveCategory(ctx context.Context, c Category) (Category, error) {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" || len(c.Name) > 100 {
		return c, errs.New(errs.CodeInvalid, "name is required").WithParam("field", "name")
	}
	if c.ID == 0 {
		res, err := s.db.ExecContext(ctx, `INSERT INTO command_categories(name, color, sort, created_at) VALUES(?,?,?,?)`, c.Name, c.Color, c.Sort, db.Now())
		if err != nil {
			return c, err
		}
		c.ID, _ = res.LastInsertId()
		return c, nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE command_categories SET name=?, color=?, sort=? WHERE id=?`, c.Name, c.Color, c.Sort, c.ID)
	return c, err
}

func (s *Store) DeleteCategory(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM command_categories WHERE id=?`, id)
	return err
}

// Runs (history of saved-command usage only)

func (s *Store) RecordRun(ctx context.Context, id, serverID int64, serverName, rendered string, executed bool) error {
	now := db.Now()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO command_runs(command_id, server_id, server_name, rendered, executed, at) VALUES(?,?,?,?,?,?)`,
		id, serverID, serverName, rendered, executed, now); err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE commands SET run_count = run_count + 1, last_run_at=? WHERE id=?`, now, id)
	_, _ = s.db.ExecContext(ctx, `DELETE FROM command_runs WHERE id NOT IN (SELECT id FROM command_runs ORDER BY id DESC LIMIT 2000)`)
	return nil
}

func (s *Store) Runs(ctx context.Context, limit int) ([]Run, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.id, r.command_id, COALESCE(c.name,''), COALESCE(r.server_id,0), r.server_name, r.rendered, r.executed, r.at
		FROM command_runs r LEFT JOIN commands c ON c.id = r.command_id ORDER BY r.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		var r Run
		if err := rows.Scan(&r.ID, &r.CommandID, &r.Name, &r.ServerID, &r.ServerName, &r.Rendered, &r.Executed, &r.At); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ClearRuns(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM command_runs`)
	return err
}

// Import / export

type exportFile struct {
	Format     string     `json:"format"`
	Version    int        `json:"version"`
	CreatedAt  string     `json:"createdAt"`
	Categories []Category `json:"categories"`
	Commands   []Command  `json:"commands"`
}

func (s *Store) Export(ctx context.Context, path string) (int, error) {
	cats, err := s.Categories(ctx)
	if err != nil {
		return 0, err
	}
	cmds, err := s.List(ctx)
	if err != nil {
		return 0, err
	}
	b, err := json.MarshalIndent(exportFile{Format: "rxssh-commands", Version: 1, CreatedAt: time.Now().UTC().Format(time.RFC3339), Categories: cats, Commands: cmds}, "", "  ")
	if err != nil {
		return 0, err
	}
	return len(cmds), os.WriteFile(path, b, 0o600)
}

func (s *Store) Import(ctx context.Context, path string) (int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var in exportFile
	if err := json.Unmarshal(b, &in); err != nil || in.Format != "rxssh-commands" {
		return 0, errs.New(errs.CodeInvalid, "not an RX SSH commands file")
	}
	existing, _ := s.Categories(ctx)
	catMap := map[int64]int64{}
	for _, c := range in.Categories {
		var found int64
		for _, e := range existing {
			if strings.EqualFold(e.Name, c.Name) {
				found = e.ID
			}
		}
		if found == 0 {
			nc, err := s.SaveCategory(ctx, Category{Name: c.Name, Color: c.Color, Sort: c.Sort})
			if err != nil {
				continue
			}
			found = nc.ID
		}
		catMap[c.ID] = found
	}
	n := 0
	for _, c := range in.Commands {
		c.ID = 0
		c.CategoryID = catMap[c.CategoryID]
		c.RunCount, c.LastRunAt = 0, 0
		if _, err := s.Save(ctx, c); err == nil {
			n++
		}
	}
	return n, nil
}

// Package editor is the file editor backend: it opens remote files for the
// built-in Monaco editor and saves them atomically (temp file in the same
// folder + rename), preserving permissions, with optional backups and
// conflict detection when someone else changed the file meanwhile.
package editor

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"

	"rxssh/internal/conn"
	"rxssh/internal/errs"
	"rxssh/internal/settings"
	"rxssh/internal/sftpx"
	"rxssh/internal/shellq"
)

type Document struct {
	Path     string `json:"path"`
	RealPath string `json:"realPath"`
	Content  string `json:"content"`
	Size     int64  `json:"size"`
	ModTime  int64  `json:"modTime"`
	Mode     uint32 `json:"mode"`
	Hash     string `json:"hash"`
	EOL      string `json:"eol"` // "lf" | "crlf"
	Language string `json:"language"`
	ReadOnly bool   `json:"readOnly"`
	BOM      bool   `json:"bom"`
}

type SaveRequest struct {
	ServerID  int64  `json:"serverId"`
	Path      string `json:"path"`
	Content   string `json:"content"`
	BaseHash  string `json:"baseHash"`
	BaseMtime int64  `json:"baseMtime"`
	Force     bool   `json:"force"`
	Backup    bool   `json:"backup"`
	BOM       bool   `json:"bom"`
}

type SaveResult struct {
	Hash    string `json:"hash"`
	ModTime int64  `json:"modTime"`
	Size    int64  `json:"size"`
	Backup  string `json:"backup,omitempty"`
}

// Conflict is returned (as error params) when the remote file changed.
type Conflict struct {
	RemoteContent string `json:"remoteContent"`
	RemoteHash    string `json:"remoteHash"`
	RemoteMtime   int64  `json:"remoteMtime"`
}

type Editor struct {
	sftp     *sftpx.Manager
	conns    *conn.Manager
	settings *settings.Manager
}

func New(s *sftpx.Manager, c *conn.Manager, st *settings.Manager) *Editor {
	return &Editor{sftp: s, conns: c, settings: st}
}

func (e *Editor) timeout() time.Duration { return e.conns.Effective().SFTPTimeout * 3 }

func hashOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// LanguageFor maps a file name to a Monaco language id.
func LanguageFor(p string) string {
	base := strings.ToLower(path.Base(p))
	switch {
	case base == "dockerfile" || strings.HasPrefix(base, "dockerfile."):
		return "dockerfile"
	case base == "makefile":
		return "makefile"
	case base == ".env" || strings.HasPrefix(base, ".env.") || strings.HasSuffix(base, ".env"):
		return "dotenv"
	case base == "nginx.conf" || strings.Contains(p, "/nginx/"):
		if strings.HasSuffix(base, ".conf") || base == "nginx.conf" || !strings.Contains(base, ".") {
			return "nginx"
		}
	case base == ".bashrc" || base == ".bash_profile" || base == ".profile" || base == ".zshrc":
		return "shell"
	}
	switch strings.TrimPrefix(path.Ext(base), ".") {
	case "json", "jsonc":
		return "json"
	case "yaml", "yml":
		return "yaml"
	case "xml", "xsd", "xsl", "svg", "plist":
		return "xml"
	case "toml":
		return "toml"
	case "ini", "cfg", "conf", "cnf", "properties", "service", "timer", "socket", "desktop":
		return "ini"
	case "sh", "bash", "zsh", "ksh":
		return "shell"
	case "go":
		return "go"
	case "py", "pyw":
		return "python"
	case "js", "mjs", "cjs", "jsx":
		return "javascript"
	case "ts", "tsx", "mts", "cts":
		return "typescript"
	case "html", "htm":
		return "html"
	case "css":
		return "css"
	case "scss":
		return "scss"
	case "less":
		return "less"
	case "md", "markdown":
		return "markdown"
	case "sql":
		return "sql"
	case "php":
		return "php"
	case "rb":
		return "ruby"
	case "rs":
		return "rust"
	case "java":
		return "java"
	case "c", "h":
		return "c"
	case "cpp", "cc", "hpp", "cxx":
		return "cpp"
	case "cs":
		return "csharp"
	case "lua":
		return "lua"
	case "ps1":
		return "powershell"
	case "dockerfile":
		return "dockerfile"
	}
	return "plaintext"
}

func isBinary(b []byte) bool {
	n := len(b)
	if n > 8000 {
		n = 8000
	}
	return bytes.IndexByte(b[:n], 0) >= 0
}

// Open reads a remote text file for editing.
func (e *Editor) Open(ctx context.Context, server int64, p string, force bool) (Document, error) {
	p, err := shellq.CleanRemote(p)
	if err != nil {
		return Document{}, errs.Wrap(errs.CodeInvalid, err)
	}
	maxBytes := int64(e.settings.Get().Editor.MaxFileMB) << 20
	if force {
		maxBytes = 100 << 20
	}
	var doc Document
	err = e.sftp.Do(ctx, server, e.timeout(), func(c *sftp.Client) error {
		real, err := c.RealPath(p)
		if err != nil {
			real = p
		}
		st, err := c.Stat(real)
		if err != nil {
			return err
		}
		if st.IsDir() {
			return errs.New(errs.CodeInvalid, "is a folder")
		}
		if st.Size() > maxBytes {
			return errs.New(errs.CodeTooLarge, fmt.Sprintf("%d", st.Size())).WithParam("size", fmt.Sprintf("%d", st.Size()))
		}
		f, err := c.Open(real)
		if err != nil {
			return err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
		if err != nil {
			return err
		}
		if isBinary(data) {
			return errs.New(errs.CodeBinaryFile, "binary file")
		}
		bom := bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF})
		text := data
		if bom {
			text = data[3:]
		}
		if !utf8.Valid(text) {
			return errs.New(errs.CodeBinaryFile, "file is not valid UTF-8")
		}
		eol := "lf"
		if bytes.Contains(text, []byte("\r\n")) {
			eol = "crlf"
		}
		readOnly := false
		if fh, werr := c.OpenFile(real, os.O_WRONLY); werr != nil {
			readOnly = true
		} else {
			fh.Close()
		}
		doc = Document{
			Path: p, RealPath: real, Content: string(text), Size: st.Size(), ModTime: st.ModTime().Unix(),
			Mode: uint32(st.Mode().Perm()), Hash: hashOf(data), EOL: eol, Language: LanguageFor(p), ReadOnly: readOnly, BOM: bom,
		}
		return nil
	})
	if err != nil {
		return Document{}, errs.Classify(err)
	}
	return doc, nil
}

func randSuffix() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Save writes the file atomically. If the remote content changed since it
// was opened (and Force is false) a conflict error carrying the remote
// content is returned so the UI can show a diff.
func (e *Editor) Save(ctx context.Context, req SaveRequest) (SaveResult, error) {
	p, err := shellq.CleanRemote(req.Path)
	if err != nil {
		return SaveResult{}, errs.Wrap(errs.CodeInvalid, err)
	}
	data := []byte(req.Content)
	if req.BOM {
		data = append([]byte{0xEF, 0xBB, 0xBF}, data...)
	}
	var out SaveResult
	err = e.sftp.Do(ctx, req.ServerID, e.timeout(), func(c *sftp.Client) error {
		real, rerr := c.RealPath(p)
		if rerr != nil {
			real = p
		}
		st, serr := c.Stat(real)
		exists := serr == nil
		if exists && !req.Force && req.BaseHash != "" {
			// Compare content, not only mtime: mtime has 1s resolution and
			// can be preserved by tools that rewrite files.
			cur, err := readAll(c, real)
			if err != nil {
				return err
			}
			if h := hashOf(cur); h != req.BaseHash {
				conflict := errs.New(errs.CodeConflict, "file changed on the server")
				conflict.WithParam("remoteHash", h).WithParam("remoteMtime", fmt.Sprintf("%d", st.ModTime().Unix()))
				conflict.WithParam("remoteContent", string(cur))
				return conflict
			}
		}
		dir := path.Dir(real)
		tmp := path.Join(dir, "."+path.Base(real)+".rxsave-"+randSuffix())
		f, err := c.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
		if err != nil {
			// Folder not writable: fall back to in-place write (not atomic,
			// but the only option when only the file itself is writable).
			if exists {
				return writeInPlace(c, real, data, &out)
			}
			return err
		}
		if _, err := f.Write(data); err != nil {
			f.Close()
			_ = c.Remove(tmp)
			return err
		}
		if err := f.Close(); err != nil {
			_ = c.Remove(tmp)
			return err
		}
		if exists {
			_ = c.Chmod(tmp, st.Mode().Perm()|(st.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky)))
			if fs, ok := st.Sys().(*sftp.FileStat); ok {
				_ = c.Chown(tmp, int(fs.UID), int(fs.GID))
			}
			if req.Backup {
				bak := real + ".bak-" + time.Now().Format("20060102-150405")
				if err := copyRemote(c, real, bak); err == nil {
					out.Backup = bak
				}
			}
		}
		if err := c.PosixRename(tmp, real); err != nil {
			if rerr := c.Rename(tmp, real); rerr != nil {
				_ = c.Remove(tmp)
				return err
			}
		}
		nst, err := c.Stat(real)
		if err == nil {
			out.ModTime = nst.ModTime().Unix()
			out.Size = nst.Size()
		}
		out.Hash = hashOf(data)
		return nil
	})
	if err != nil {
		return SaveResult{}, errs.Classify(err)
	}
	return out, nil
}

func readAll(c *sftp.Client, p string) ([]byte, error) {
	f, err := c.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 100<<20))
}

func writeInPlace(c *sftp.Client, p string, data []byte, out *SaveResult) error {
	f, err := c.OpenFile(p, os.O_WRONLY|os.O_TRUNC)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if st, err := c.Stat(p); err == nil {
		out.ModTime, out.Size = st.ModTime().Unix(), st.Size()
	}
	out.Hash = hashOf(data)
	return nil
}

func copyRemote(c *sftp.Client, src, dst string) error {
	in, err := c.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	o, err := c.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	if _, err := io.Copy(o, in); err != nil {
		o.Close()
		return err
	}
	return o.Close()
}

// Preview returns a data: URL for images (up to 15 MiB).
func (e *Editor) Preview(ctx context.Context, server int64, p string) (string, error) {
	p, err := shellq.CleanRemote(p)
	if err != nil {
		return "", errs.Wrap(errs.CodeInvalid, err)
	}
	var data []byte
	err = e.sftp.Do(ctx, server, e.timeout(), func(c *sftp.Client) error {
		st, err := c.Stat(p)
		if err != nil {
			return err
		}
		if st.Size() > 15<<20 {
			return errs.New(errs.CodeTooLarge, fmt.Sprintf("%d", st.Size()))
		}
		data, err = readAll(c, p)
		return err
	})
	if err != nil {
		return "", errs.Classify(err)
	}
	mime := http.DetectContentType(data)
	if strings.HasSuffix(strings.ToLower(p), ".svg") {
		// SVG is rendered inside an <img>, which never runs its scripts.
		mime = "image/svg+xml"
	}
	if !strings.HasPrefix(mime, "image/") {
		return "", errs.New(errs.CodeUnsupported, "not an image")
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// Stat reports the current remote hash/mtime (used to detect external
// changes while a tab is open).
func (e *Editor) Stat(ctx context.Context, server int64, p string) (map[string]any, error) {
	p, err := shellq.CleanRemote(p)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInvalid, err)
	}
	var out map[string]any
	err = e.sftp.Do(ctx, server, e.timeout(), func(c *sftp.Client) error {
		st, err := c.Stat(p)
		if err != nil {
			return err
		}
		out = map[string]any{"modTime": st.ModTime().Unix(), "size": st.Size()}
		return nil
	})
	if err != nil {
		return nil, errs.Classify(err)
	}
	return out, nil
}

// Package localfs backs the optional local (Windows) file manager pane.
package localfs

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"rxssh/internal/errs"
)

type Entry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	IsDir   bool   `json:"isDir"`
	ModTime int64  `json:"modTime"`
	Hidden  bool   `json:"hidden"`
}

type Listing struct {
	Path    string  `json:"path"`
	Parent  string  `json:"parent"`
	Entries []Entry `json:"entries"`
}

func clean(p string) (string, error) {
	p = filepath.Clean(strings.TrimSpace(p))
	if !filepath.IsAbs(p) {
		return "", errs.New(errs.CodeInvalid, "path must be absolute")
	}
	return p, nil
}

// Drives lists available drive roots on Windows.
func Drives() []string {
	if runtime.GOOS != "windows" {
		return []string{"/"}
	}
	var out []string
	for c := 'A'; c <= 'Z'; c++ {
		root := string(c) + `:\`
		if _, err := os.Stat(root); err == nil {
			out = append(out, root)
		}
	}
	return out
}

func Home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return `C:\`
	}
	return h
}

func List(dir string, showHidden bool) (Listing, error) {
	dir, err := clean(dir)
	if err != nil {
		return Listing{}, err
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		return Listing{}, errs.Classify(err)
	}
	parent := filepath.Dir(dir)
	if parent == dir {
		parent = ""
	}
	out := Listing{Path: dir, Parent: parent, Entries: make([]Entry, 0, len(des))}
	for _, de := range des {
		info, err := de.Info()
		if err != nil {
			continue
		}
		hidden := strings.HasPrefix(de.Name(), ".") || isHidden(filepath.Join(dir, de.Name()))
		if hidden && !showHidden {
			continue
		}
		out.Entries = append(out.Entries, Entry{
			Name: de.Name(), Path: filepath.Join(dir, de.Name()), Size: info.Size(), IsDir: de.IsDir(),
			ModTime: info.ModTime().Unix(), Hidden: hidden,
		})
	}
	sort.SliceStable(out.Entries, func(i, j int) bool {
		a, b := out.Entries[i], out.Entries[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out, nil
}

func validName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `<>:"/\|?*`) {
		return errs.New(errs.CodeInvalid, "invalid name")
	}
	return nil
}

func Mkdir(parent, name string) (string, error) {
	parent, err := clean(parent)
	if err != nil {
		return "", err
	}
	if err := validName(name); err != nil {
		return "", err
	}
	p := filepath.Join(parent, name)
	if err := os.Mkdir(p, 0o755); err != nil {
		return "", errs.Classify(err)
	}
	return p, nil
}

func Rename(p, newName string) (string, error) {
	p, err := clean(p)
	if err != nil {
		return "", err
	}
	if err := validName(newName); err != nil {
		return "", err
	}
	dst := filepath.Join(filepath.Dir(p), newName)
	if _, err := os.Lstat(dst); err == nil {
		return "", errs.New(errs.CodeExists, dst)
	}
	if err := os.Rename(p, dst); err != nil {
		return "", errs.Classify(err)
	}
	return dst, nil
}

// Delete removes files or folders (recursively) after UI confirmation.
func Delete(paths []string) error {
	for _, raw := range paths {
		p, err := clean(raw)
		if err != nil {
			return err
		}
		if filepath.Dir(p) == p {
			return errs.New(errs.CodeInvalid, "refusing to delete a drive root")
		}
		if err := os.RemoveAll(p); err != nil {
			return errs.Classify(err)
		}
	}
	return nil
}

// Reveal opens Windows Explorer with the item selected.
func Reveal(p string) error {
	p, err := clean(p)
	if err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return errors.New("unsupported")
	}
	cmd := exec.Command("explorer.exe", "/select,", p)
	hideWindow(cmd)
	return cmd.Start()
}

// Open opens a file or folder with its default Windows application.
func Open(p string) error {
	p, err := clean(p)
	if err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return errors.New("unsupported")
	}
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", p)
	hideWindow(cmd)
	return cmd.Start()
}

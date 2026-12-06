// Package shellq builds remote shell commands safely. Every dynamic value is
// single-quoted (POSIX), and paths/names are validated first, so user input
// can never break out of its argument (command injection) or walk outside an
// intended directory (path traversal).
package shellq

import (
	"errors"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Quote returns s as one POSIX shell word.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Join quotes and joins several words.
func Join(words ...string) string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = Quote(w)
	}
	return strings.Join(out, " ")
}

var ErrBadPath = errors.New("invalid remote path")

// CleanRemote validates and cleans an absolute POSIX path.
func CleanRemote(p string) (string, error) {
	if p == "" || strings.ContainsRune(p, 0) {
		return "", ErrBadPath
	}
	if !strings.HasPrefix(p, "/") {
		return "", ErrBadPath
	}
	return path.Clean(p), nil
}

// MustAbs is CleanRemote for paths that may be relative to base.
func Resolve(base, p string) (string, error) {
	if strings.ContainsRune(p, 0) {
		return "", ErrBadPath
	}
	if strings.HasPrefix(p, "/") {
		return path.Clean(p), nil
	}
	if base == "" {
		base = "/"
	}
	return path.Clean(path.Join(base, p)), nil
}

// SafeName validates a single path element (file or folder name).
func SafeName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return errors.New("invalid file name")
	}
	if len(name) > 255 {
		return errors.New("file name too long")
	}
	return nil
}

// Within reports whether child is base itself or inside base.
func Within(base, child string) bool {
	base = path.Clean(base)
	child = path.Clean(child)
	if base == "/" {
		return strings.HasPrefix(child, "/")
	}
	return child == base || strings.HasPrefix(child, base+"/")
}

// SafeArchiveEntry rejects archive members that would escape the
// extraction directory (Zip Slip): absolute paths, drive letters,
// backslash tricks and any ".." element.
func SafeArchiveEntry(name string) bool {
	if name == "" {
		return true
	}
	if strings.ContainsRune(name, 0) {
		return false
	}
	n := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(n, "/") || (len(n) > 1 && n[1] == ':') {
		return false
	}
	for _, part := range strings.Split(n, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

var unitRe = regexp.MustCompile(`^[A-Za-z0-9@._:\\-]{1,255}$`)

// ValidUnit validates a systemd unit name.
func ValidUnit(u string) bool { return unitRe.MatchString(u) && !strings.HasPrefix(u, "-") }

var ownerRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_.-]{0,31}\$?|[0-9]{1,10})?(:([A-Za-z_][A-Za-z0-9_.-]{0,31}\$?|[0-9]{1,10}))?$`)

// ValidOwner validates an "owner[:group]" spec for chown.
func ValidOwner(s string) bool { return s != "" && s != ":" && ownerRe.MatchString(s) }

var modeRe = regexp.MustCompile(`^[0-7]{3,4}$`)

// ParseMode parses an octal permission string such as 755 or 0644.
func ParseMode(s string) (uint32, error) {
	if !modeRe.MatchString(s) {
		return 0, errors.New("invalid permission mode")
	}
	v, err := strconv.ParseUint(s, 8, 32)
	return uint32(v), err
}

// ValidSignal limits signals to a known set.
func ValidSignal(s string) bool {
	switch s {
	case "TERM", "KILL", "INT", "HUP", "STOP", "CONT", "QUIT", "USR1", "USR2":
		return true
	}
	return false
}

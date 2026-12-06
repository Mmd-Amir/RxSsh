package archive

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"rxssh/internal/conn"
	"rxssh/internal/errs"
	"rxssh/internal/shellq"
	"rxssh/internal/sshx"
)

// The archive listing is streamed and parsed one line at a time, with no
// output cap: an archive with millions of members is validated completely
// (a truncated listing would let unchecked members through) while the app
// keeps only what the caller asks for.

// lineParser turns listing output into entries, one line at a time.
type lineParser interface {
	// feed consumes one stdout line and returns an entry when one is complete.
	feed(line string) (Entry, bool)
	// flush returns the last pending entry, if any.
	flush() (Entry, bool)
}

// listCommand returns the listing command for format f, its parser, and
// whether the listing reports member sizes.
func listCommand(f Format, t Tools, q string) (string, lineParser, bool) {
	switch f {
	case FTar:
		return "tar -tvf " + q, tarParser{}, true
	case FTarGz, FTgz:
		return "tar -z -tvf " + q, tarParser{}, true
	case FTarBz:
		return "tar -j -tvf " + q, tarParser{}, true
	case FTarXz:
		return "tar -J -tvf " + q, tarParser{}, true
	case FZip:
		switch {
		case t.Unzip:
			return "unzip -Z -l " + q + " 2>/dev/null || unzip -l " + q, zipParser{}, true
		case t.SevenZ != "":
			return t.SevenZ + " l -slt -- " + q, &sevenZParser{}, true
		default:
			return "bsdtar -tf " + q, bsdtarParser{}, false
		}
	case F7z:
		return t.SevenZ + " l -slt -- " + q, &sevenZParser{}, true
	case FRar:
		switch {
		case t.Unrar:
			return "unrar lt -- " + q, &unrarParser{}, true
		case t.SevenZ != "":
			return t.SevenZ + " l -slt -- " + q, &sevenZParser{}, true
		default:
			return "bsdtar -tf " + q, bsdtarParser{}, false
		}
	}
	return "", nil, false
}

var errStopScan = errors.New("stop scan")

// scan streams the listing of archive p and calls fn for every member, in
// archive order. fn returning errStopScan ends the scan early without error;
// any other error is returned. It reports whether member sizes are known.
func (m *Manager) scan(ctx context.Context, server int64, p string, f Format, t Tools, fn func(Entry) error) (bool, error) {
	cmd, parser, sized := listCommand(f, t, shellq.Quote(p))
	if parser == nil {
		return false, errs.New(errs.CodeUnsupported, "unknown archive format")
	}
	lease, err := m.conns.Acquire(ctx, server, conn.LaneOps)
	if err != nil {
		return sized, err
	}
	defer lease.Release()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		mu      sync.Mutex
		stopErr error
		errTail []string
	)
	handle := func(e Entry) {
		if stopErr != nil {
			return
		}
		if err := fn(e); err != nil {
			stopErr = err
			cancel()
		}
	}
	code, err := sshx.ExecStream(ctx, lease.Client.Client, cmd, nil, func(stream, line string) {
		mu.Lock()
		defer mu.Unlock()
		if stream == "stderr" {
			errTail = append(lastN(errTail, 19), line)
			return
		}
		if e, ok := parser.feed(line); ok {
			handle(e)
		}
	})
	mu.Lock()
	defer mu.Unlock()
	if stopErr != nil {
		if errors.Is(stopErr, errStopScan) {
			return sized, nil
		}
		return sized, stopErr
	}
	if err != nil {
		return sized, err
	}
	if e, ok := parser.flush(); ok {
		handle(e)
		if stopErr != nil && !errors.Is(stopErr, errStopScan) {
			return sized, stopErr
		}
	}
	if code != 0 {
		return sized, errs.New(errs.CodeCommandFailed, strings.TrimSpace(strings.Join(errTail, "\n")))
	}
	return sized, nil
}

// ---------------------------------------------------------------- parsers

var tarVerboseRe = regexp.MustCompile(`^([-dlhcbps])\S*\s+\S+\s+(\d+)\s+\S+\s+\S+\s+(.*)$`)

type tarParser struct{}

func (tarParser) feed(line string) (Entry, bool) {
	m := tarVerboseRe.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return Entry{}, false
	}
	size, _ := strconv.ParseInt(m[2], 10, 64)
	name := m[3]
	// Drop "date time" columns that the regex left in name.
	fields := strings.SplitN(name, " ", 3)
	if len(fields) == 3 && strings.Contains(fields[0], "-") && strings.Contains(fields[1], ":") {
		name = fields[2]
	}
	e := Entry{Name: name, Size: size, IsDir: m[1] == "d"}
	if m[1] == "l" || m[1] == "h" {
		if i := strings.Index(name, " -> "); i >= 0 {
			e.Name, e.Link = name[:i], name[i+4:]
		} else if i := strings.Index(name, " link to "); i >= 0 {
			e.Name, e.Link = name[:i], name[i+9:]
		}
	}
	return e, true
}

func (tarParser) flush() (Entry, bool) { return Entry{}, false }

type zipParser struct{}

func (zipParser) feed(line string) (Entry, bool) {
	f := strings.Fields(line)
	// zipinfo -l: mode version os size type csize method date time name
	if len(f) >= 10 && len(f[0]) == 10 && (f[0][0] == '-' || f[0][0] == 'd' || f[0][0] == 'l') {
		size, _ := strconv.ParseInt(f[3], 10, 64)
		name := strings.Join(f[9:], " ")
		e := Entry{Name: name, Size: size, IsDir: f[0][0] == 'd' || strings.HasSuffix(name, "/")}
		if f[0][0] == 'l' {
			e.Link = "?"
		}
		return e, true
	}
	// "unzip -l" fallback: size date time name
	if len(f) >= 4 && isDigits(f[0]) && strings.Contains(f[1], "-") {
		size, _ := strconv.ParseInt(f[0], 10, 64)
		name := strings.Join(f[3:], " ")
		return Entry{Name: name, Size: size, IsDir: strings.HasSuffix(name, "/")}, true
	}
	return Entry{}, false
}

func (zipParser) flush() (Entry, bool) { return Entry{}, false }

type bsdtarParser struct{}

func (bsdtarParser) feed(line string) (Entry, bool) {
	l := strings.TrimRight(line, "\r")
	if l == "" {
		return Entry{}, false
	}
	return Entry{Name: l, IsDir: strings.HasSuffix(l, "/")}, true
}

func (bsdtarParser) flush() (Entry, bool) { return Entry{}, false }

// sevenZParser reads "7z l -slt" blocks; members start after the
// "----------" separator, each block beginning with "Path = ".
type sevenZParser struct {
	started bool
	cur     *Entry
}

func (p *sevenZParser) feed(line string) (Entry, bool) {
	line = strings.TrimRight(line, "\r")
	if strings.HasPrefix(line, "----------") {
		p.started = true
		return Entry{}, false
	}
	if !p.started {
		return Entry{}, false
	}
	k, v, ok := strings.Cut(line, " = ")
	if !ok {
		return Entry{}, false
	}
	switch k {
	case "Path":
		prev, had := p.flush()
		p.cur = &Entry{Name: v}
		return prev, had
	case "Size":
		if p.cur != nil {
			p.cur.Size, _ = strconv.ParseInt(v, 10, 64)
		}
	case "Folder":
		if p.cur != nil {
			p.cur.IsDir = v == "+"
		}
	case "Attributes":
		if p.cur != nil && strings.HasPrefix(v, "D") {
			p.cur.IsDir = true
		}
		if p.cur != nil && strings.Contains(v, " l") && p.cur.Link == "" {
			p.cur.Link = "?"
		}
	case "Symbolic Link":
		if p.cur != nil && v != "" {
			p.cur.Link = v
		}
	}
	return Entry{}, false
}

func (p *sevenZParser) flush() (Entry, bool) {
	if p.cur == nil {
		return Entry{}, false
	}
	e := *p.cur
	p.cur = nil
	return e, true
}

// unrarParser reads "unrar lt" blocks, each beginning with "Name: ".
type unrarParser struct {
	cur *Entry
}

func (p *unrarParser) feed(line string) (Entry, bool) {
	k, v, ok := strings.Cut(strings.TrimSpace(line), ": ")
	if !ok {
		return Entry{}, false
	}
	switch k {
	case "Name":
		prev, had := p.flush()
		p.cur = &Entry{Name: v}
		return prev, had
	case "Type":
		if p.cur != nil {
			lv := strings.ToLower(v)
			p.cur.IsDir = strings.Contains(lv, "directory")
			if strings.Contains(lv, "link") && p.cur.Link == "" {
				p.cur.Link = "?"
			}
		}
	case "Size":
		if p.cur != nil {
			p.cur.Size, _ = strconv.ParseInt(v, 10, 64)
		}
	case "Target":
		if p.cur != nil {
			p.cur.Link = v
		}
	}
	return Entry{}, false
}

func (p *unrarParser) flush() (Entry, bool) {
	if p.cur == nil {
		return Entry{}, false
	}
	e := *p.cur
	p.cur = nil
	return e, true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func lastN(s []string, n int) []string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}

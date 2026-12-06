// Package monitor is the server monitor. It reads real metrics from /proc
// and standard tools with one small command per interval on the dedicated
// monitor lane. Nothing is installed on the server. In weak-internet mode the
// interval grows (or polling pauses) to save bandwidth.
package monitor

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"rxssh/internal/conn"
	"rxssh/internal/errs"
	"rxssh/internal/events"
	"rxssh/internal/shellq"
	"rxssh/internal/sshx"
)

type SystemInfo struct {
	Hostname string `json:"hostname"`
	OS       string `json:"os"`
	Kernel   string `json:"kernel"`
	Arch     string `json:"arch"`
	CPUModel string `json:"cpuModel"`
	Cores    int    `json:"cores"`
}

type Disk struct {
	Mount string `json:"mount"`
	FS    string `json:"fs"`
	Total int64  `json:"total"`
	Used  int64  `json:"used"`
	Free  int64  `json:"free"`
}

type Snapshot struct {
	At        int64      `json:"at"`
	Info      SystemInfo `json:"info"`
	CPU       float64    `json:"cpu"`
	MemTotal  int64      `json:"memTotal"`
	MemUsed   int64      `json:"memUsed"`
	MemAvail  int64      `json:"memAvail"`
	SwapTotal int64      `json:"swapTotal"`
	SwapUsed  int64      `json:"swapUsed"`
	Load      [3]float64 `json:"load"`
	Uptime    int64      `json:"uptime"`
	NetRx     int64      `json:"netRx"` // bytes/s
	NetTx     int64      `json:"netTx"`
	Disks     []Disk     `json:"disks"`
	Paused    bool       `json:"paused"`
	Error     string     `json:"error,omitempty"`
}

type Process struct {
	PID     int     `json:"pid"`
	User    string  `json:"user"`
	CPU     float64 `json:"cpu"`
	Mem     float64 `json:"mem"`
	RSS     int64   `json:"rss"`
	Elapsed string  `json:"elapsed"`
	Command string  `json:"command"`
	Args    string  `json:"args"`
}

type watcher struct {
	refs   int
	cancel context.CancelFunc
	info   *SystemInfo
	last   *Snapshot
}

type Monitor struct {
	conns *conn.Manager
	bus   *events.Bus

	mu       sync.Mutex
	watchers map[int64]*watcher
}

func New(c *conn.Manager, bus *events.Bus) *Monitor {
	return &Monitor{conns: c, bus: bus, watchers: map[int64]*watcher{}}
}

func (m *Monitor) exec(ctx context.Context, server int64, cmd string) (*sshx.ExecResult, error) {
	lease, err := m.conns.Acquire(ctx, server, conn.LaneMonitor)
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	return sshx.Exec(ctx, lease.Client.Client, cmd, nil)
}

// Start subscribes to live metrics for server (reference counted).
func (m *Monitor) Start(server int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if w, ok := m.watchers[server]; ok {
		w.refs++
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &watcher{refs: 1, cancel: cancel}
	m.watchers[server] = w
	go m.loop(ctx, server, w)
}

// Stop releases one subscription.
func (m *Monitor) Stop(server int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if w, ok := m.watchers[server]; ok {
		w.refs--
		if w.refs <= 0 {
			w.cancel()
			delete(m.watchers, server)
		}
	}
}

// StopServer removes every subscription of a server (on disconnect).
func (m *Monitor) StopServer(server int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if w, ok := m.watchers[server]; ok {
		w.cancel()
		delete(m.watchers, server)
	}
}

func (m *Monitor) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, w := range m.watchers {
		w.cancel()
		delete(m.watchers, id)
	}
}

// Last returns the latest snapshot for server.
func (m *Monitor) Last(server int64) *Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	if w, ok := m.watchers[server]; ok {
		return w.last
	}
	return nil
}

const infoScript = `uname -s 2>/dev/null; echo '--'; uname -r 2>/dev/null; echo '--'; uname -m 2>/dev/null; echo '--'; hostname 2>/dev/null || cat /etc/hostname; echo '--';
( . /etc/os-release 2>/dev/null && echo "$PRETTY_NAME" ) || cat /etc/redhat-release 2>/dev/null || uname -o; echo '--';
grep -m1 -E 'model name|Hardware|Processor' /proc/cpuinfo 2>/dev/null | cut -d: -f2-; echo '--'; nproc 2>/dev/null || grep -c ^processor /proc/cpuinfo`

const statScript = `head -n1 /proc/stat; echo '--RX--'; cat /proc/meminfo; echo '--RX--'; cat /proc/loadavg; echo '--RX--'; cat /proc/uptime; echo '--RX--'; cat /proc/net/dev; echo '--RX--'; df -kPT 2>/dev/null || df -kP`

type cpuTimes struct{ idle, total uint64 }

type netCounters struct {
	rx, tx uint64
	at     time.Time
}

func (m *Monitor) loop(ctx context.Context, server int64, w *watcher) {
	var prevCPU *cpuTimes
	var prevNet *netCounters
	failures := 0
	for {
		eff := m.conns.Effective()
		interval := eff.MonitorInterval
		if eff.MonitorPaused {
			m.bus.Emit("monitor:"+strconv.FormatInt(server, 10), Snapshot{At: time.Now().Unix(), Paused: true})
		} else {
			snap, cpu, net, err := m.poll(ctx, server, w, prevCPU, prevNet)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				failures++
				snap = &Snapshot{At: time.Now().Unix(), Error: errs.Wire(err).Error()}
				if w.info != nil {
					snap.Info = *w.info
				}
			} else {
				failures = 0
				prevCPU, prevNet = cpu, net
				m.mu.Lock()
				w.last = snap
				m.mu.Unlock()
			}
			m.bus.Emit("monitor:"+strconv.FormatInt(server, 10), snap)
			if failures > 0 {
				// Back off on errors so a dead link is not hammered.
				extra := time.Duration(failures) * interval
				if extra > 2*time.Minute {
					extra = 2 * time.Minute
				}
				interval += extra
			}
		}
		t := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

func (m *Monitor) poll(ctx context.Context, server int64, w *watcher, prevCPU *cpuTimes, prevNet *netCounters) (*Snapshot, *cpuTimes, *netCounters, error) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if w.info == nil {
		res, err := m.exec(cctx, server, infoScript)
		if err != nil {
			return nil, nil, nil, err
		}
		parts := strings.Split(string(res.Stdout), "--\n")
		get := func(i int) string {
			if i < len(parts) {
				return strings.TrimSpace(parts[i])
			}
			return ""
		}
		cores, _ := strconv.Atoi(get(6))
		info := &SystemInfo{
			OS: get(4), Kernel: get(1), Arch: get(2), Hostname: get(3), CPUModel: strings.TrimSpace(get(5)), Cores: cores,
		}
		if info.OS == "" {
			info.OS = get(0)
		}
		w.info = info
	}
	res, err := m.exec(cctx, server, statScript)
	if err != nil {
		return nil, nil, nil, err
	}
	sec := strings.Split(string(res.Stdout), "--RX--\n")
	if len(sec) < 6 || !strings.HasPrefix(strings.TrimSpace(sec[0]), "cpu") {
		return nil, nil, nil, errs.New(errs.CodeUnsupported, "this server does not expose Linux /proc metrics")
	}
	now := time.Now()
	snap := &Snapshot{At: now.Unix(), Info: *w.info}

	// CPU
	f := strings.Fields(sec[0])
	var cur cpuTimes
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		if i == 7 { // steal is busy time for the guest; guest/guest_nice are already in user
			cur.total += n
			continue
		}
		if i >= 8 {
			continue
		}
		cur.total += n
		if i == 3 || i == 4 { // idle + iowait
			cur.idle += n
		}
	}
	if prevCPU != nil && cur.total > prevCPU.total {
		dt := float64(cur.total - prevCPU.total)
		di := float64(cur.idle - prevCPU.idle)
		snap.CPU = (1 - di/dt) * 100
		if snap.CPU < 0 {
			snap.CPU = 0
		}
	}

	// Memory
	mem := map[string]int64{}
	for _, line := range strings.Split(sec[1], "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fs := strings.Fields(v)
		if len(fs) == 0 {
			continue
		}
		n, _ := strconv.ParseInt(fs[0], 10, 64)
		mem[k] = n * 1024
	}
	snap.MemTotal = mem["MemTotal"]
	snap.MemAvail = mem["MemAvailable"]
	if snap.MemAvail == 0 {
		snap.MemAvail = mem["MemFree"] + mem["Buffers"] + mem["Cached"]
	}
	snap.MemUsed = snap.MemTotal - snap.MemAvail
	snap.SwapTotal = mem["SwapTotal"]
	snap.SwapUsed = mem["SwapTotal"] - mem["SwapFree"]

	// Load
	lf := strings.Fields(sec[2])
	for i := 0; i < 3 && i < len(lf); i++ {
		snap.Load[i], _ = strconv.ParseFloat(lf[i], 64)
	}
	// Uptime
	if uf := strings.Fields(sec[3]); len(uf) > 0 {
		v, _ := strconv.ParseFloat(uf[0], 64)
		snap.Uptime = int64(v)
	}
	// Network (all non-loopback interfaces)
	var nc netCounters
	nc.at = now
	for _, line := range strings.Split(sec[4], "\n") {
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "lo" || strings.HasPrefix(name, "Inter") || strings.HasPrefix(name, " face") {
			continue
		}
		fs := strings.Fields(rest)
		if len(fs) < 9 {
			continue
		}
		rx, _ := strconv.ParseUint(fs[0], 10, 64)
		tx, _ := strconv.ParseUint(fs[8], 10, 64)
		nc.rx += rx
		nc.tx += tx
	}
	if prevNet != nil {
		dt := now.Sub(prevNet.at).Seconds()
		if dt > 0 && nc.rx >= prevNet.rx && nc.tx >= prevNet.tx {
			snap.NetRx = int64(float64(nc.rx-prevNet.rx) / dt)
			snap.NetTx = int64(float64(nc.tx-prevNet.tx) / dt)
		}
	}
	// Disks
	skip := map[string]bool{"tmpfs": true, "devtmpfs": true, "squashfs": true, "overlay": true, "proc": true, "sysfs": true, "efivarfs": true}
	lines := strings.Split(strings.TrimSpace(sec[5]), "\n")
	typed := len(lines) > 0 && strings.Contains(lines[0], "Type")
	for _, line := range lines[1:] {
		fs := strings.Fields(line)
		var fstype string
		if typed {
			if len(fs) < 7 {
				continue
			}
			fstype = fs[1]
			fs = append(fs[:1], fs[2:]...)
		}
		if len(fs) < 6 || skip[fstype] || strings.HasPrefix(fs[0], "/dev/loop") {
			continue
		}
		total, _ := strconv.ParseInt(fs[1], 10, 64)
		used, _ := strconv.ParseInt(fs[2], 10, 64)
		free, _ := strconv.ParseInt(fs[3], 10, 64)
		if total == 0 {
			continue
		}
		snap.Disks = append(snap.Disks, Disk{Mount: strings.Join(fs[5:], " "), FS: fstype, Total: total * 1024, Used: used * 1024, Free: free * 1024})
	}
	return snap, &cur, &nc, nil
}

// Processes lists processes sorted by CPU (top 400).
func (m *Monitor) Processes(ctx context.Context, server int64) ([]Process, error) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := m.exec(cctx, server, `ps -eo pid=,user=,pcpu=,pmem=,rss=,etime=,comm=,args= --sort=-pcpu 2>/dev/null | head -n 400 || ps -eo pid,user,pcpu,pmem,rss,etime,comm,args | tail -n +2 | head -n 400`)
	if err != nil {
		return nil, err
	}
	out := []Process{}
	for _, line := range strings.Split(string(res.Stdout), "\n") {
		f := strings.Fields(line)
		if len(f) < 7 {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		cpu, _ := strconv.ParseFloat(f[2], 64)
		mem, _ := strconv.ParseFloat(f[3], 64)
		rss, _ := strconv.ParseInt(f[4], 10, 64)
		p := Process{PID: pid, User: f[1], CPU: cpu, Mem: mem, RSS: rss * 1024, Elapsed: f[5], Command: f[6]}
		if len(f) > 7 {
			p.Args = strings.Join(f[7:], " ")
		}
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CPU > out[j].CPU })
	return out, nil
}

// Kill sends a signal to a process after the user confirmed in the UI.
func (m *Monitor) Kill(ctx context.Context, server int64, pid int, signal string) error {
	if pid <= 1 {
		return errs.New(errs.CodeInvalid, "refusing to signal this process")
	}
	if !shellq.ValidSignal(signal) {
		return errs.New(errs.CodeInvalid, "invalid signal")
	}
	res, err := m.exec(ctx, server, "kill -"+signal+" "+strconv.Itoa(pid))
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		msg := strings.TrimSpace(string(res.Stderr))
		if strings.Contains(strings.ToLower(msg), "not permitted") {
			return errs.New(errs.CodePermission, msg)
		}
		return errs.New(errs.CodeCommandFailed, msg)
	}
	return nil
}

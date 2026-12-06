// Package core wires every manager together and owns the application
// lifecycle. A failure inside one server session is contained by its own
// manager; nothing here lets one connection crash the process.
package core

import (
	"context"
	"log/slog"
	"time"

	"rxssh/internal/archive"
	"rxssh/internal/backup"
	"rxssh/internal/commands"
	"rxssh/internal/config"
	"rxssh/internal/conn"
	"rxssh/internal/db"
	"rxssh/internal/editor"
	"rxssh/internal/events"
	"rxssh/internal/logger"
	"rxssh/internal/monitor"
	"rxssh/internal/netq"
	"rxssh/internal/remotefs"
	"rxssh/internal/servers"
	"rxssh/internal/services"
	"rxssh/internal/settings"
	"rxssh/internal/sftpx"
	"rxssh/internal/sshx"
	"rxssh/internal/terminal"
	"rxssh/internal/transfer"
	"rxssh/internal/tunnel"
)

type Core struct {
	Paths     *config.Paths
	Log       *slog.Logger
	LogFile   *logger.Rotating
	DB        *db.DB
	Settings  *settings.Manager
	Bus       *events.Bus
	Prompts   *Prompts
	Servers   *servers.Store
	Known     *servers.KnownHosts
	Dialer    *sshx.Dialer
	Ctl       *netq.Controller
	Conns     *conn.Manager
	SFTP      *sftpx.Manager
	FS        *remotefs.FS
	Terms     *terminal.Manager
	Transfers *transfer.Engine
	Archive   *archive.Manager
	Editor    *editor.Editor
	Monitor   *monitor.Monitor
	Services  *services.Manager
	Tunnels   *tunnel.Manager
	Commands  *commands.Store

	Restored bool

	ctx    context.Context
	cancel context.CancelFunc
}

// CtlConfig maps settings to bandwidth controller configuration.
func CtlConfig(s settings.Settings, weak bool) netq.Config {
	return netq.Config{
		UploadMode:       netq.Mode(s.Transfer.UploadMode),
		UploadLimit:      int64(s.Transfer.UploadLimitKB) * 1024,
		DownloadMode:     netq.Mode(s.Transfer.DownloadMode),
		DownloadLimit:    int64(s.Transfer.DownloadLimitKB) * 1024,
		ReservePercent:   s.Transfer.ReservePercent,
		TerminalPriority: s.Transfer.TerminalPriority,
		Weak:             weak,
	}
}

// New builds the application core. It does not start background work.
func New() (*Core, error) {
	paths, err := config.Resolve()
	if err != nil {
		return nil, err
	}
	restored, rerr := backup.ApplyPending(paths.Root, paths.DB)

	d, err := db.Open(paths.DB)
	if err != nil {
		return nil, err
	}
	st, err := settings.NewManager(d)
	if err != nil {
		d.Close()
		return nil, err
	}
	cur := st.Get()
	log, rot, err := logger.New(paths.Logs, cur.Logs.Level, cur.Logs.KeepDays)
	if err != nil {
		d.Close()
		return nil, err
	}
	if rerr != nil {
		log.Error("applying staged restore failed", "err", rerr.Error())
	}
	log.Info("RX SSH starting", "version", config.Version, "portable", paths.Portable)

	bus := events.New()
	prompts := NewPrompts(bus)
	srv := servers.NewStore(d)
	known := servers.NewKnownHosts(d)
	dialer := sshx.NewDialer(known, prompts, srv, log)
	ctl := netq.NewController(CtlConfig(cur, cur.Network.WeakMode))
	conns := conn.NewManager(dialer, srv, srv, st, ctl, bus, log, servers.WipeTarget)
	sm := sftpx.NewManager(conns)

	c := &Core{
		Paths: paths, Log: log, LogFile: rot, DB: d, Settings: st, Bus: bus, Prompts: prompts,
		Servers: srv, Known: known, Dialer: dialer, Ctl: ctl, Conns: conns, SFTP: sm,
		FS:        remotefs.New(sm, conns, d),
		Terms:     terminal.NewManager(conns, bus, st, ctl, log),
		Transfers: transfer.NewEngine(d, conns, sm, ctl, bus, st, log),
		Archive:   archive.New(conns, bus),
		Editor:    editor.New(sm, conns, st),
		Monitor:   monitor.New(conns, bus),
		Services:  services.New(conns, bus),
		Tunnels:   tunnel.New(d, conns, bus, log),
		Commands:  commands.NewStore(d),
		Restored:  restored,
	}
	c.ctx, c.cancel = context.WithCancel(context.Background())

	st.Subscribe(func(s settings.Settings) {
		ctl.Apply(CtlConfig(s, conns.WeakActive()))
		c.Transfers.Wake()
	})
	conns.OnWeakChange(func(active bool) {
		ctl.Apply(CtlConfig(st.Get(), active))
		c.Transfers.Wake()
	})
	conns.OnStatus(func(s conn.Status) {
		if s.State == "connected" && s.RTTMs == 0 {
			c.Transfers.RetryNowForServer(s.ServerID)
		}
	})
	return c, nil
}

// Ctx is cancelled when the application shuts down.
func (c *Core) Ctx() context.Context { return c.ctx }

// Startup runs after the window exists.
func (c *Core) Startup(wctx context.Context) {
	c.Bus.SetContext(wctx)
	if err := c.Transfers.Start(c.ctx); err != nil {
		c.Log.Error("transfer engine start failed", "err", err.Error())
	}
	go c.Tunnels.AutoStart(c.ctx)
	go func() {
		backup.AutoBackup(c.DB, c.Paths.Backups, 7)
		c.FS.PrunePathHistory(c.ctx)
	}()
	go func() {
		tk := time.NewTicker(30 * time.Minute)
		defer tk.Stop()
		for {
			select {
			case <-c.ctx.Done():
				return
			case <-tk.C:
				c.DB.Checkpoint()
			}
		}
	}()
}

// Shutdown stops everything in dependency order and releases resources.
func (c *Core) Shutdown() {
	c.Log.Info("RX SSH shutting down")
	c.cancel()
	c.Transfers.Stop()
	c.Monitor.StopAll()
	c.Services.StopAll()
	c.Tunnels.StopAll()
	c.Terms.CloseAll()
	c.SFTP.Close()
	c.Conns.CloseAll()
	c.Ctl.Close()
	c.DB.Checkpoint()
	_ = c.DB.Close()
	_ = c.LogFile.Close()
}

// DisconnectServer closes everything tied to one server.
func (c *Core) DisconnectServer(id int64) {
	c.Monitor.StopServer(id)
	c.Tunnels.StopServer(id)
	c.Terms.CloseServer(id)
	c.SFTP.Invalidate(id)
	c.Conns.Disconnect(id)
}

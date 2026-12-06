//go:build windows

// Package winint is the Windows integration layer (system tray).
package winint

import (
	"sync"

	"fyne.io/systray"
)

// Tray shows an optional notification-area icon with Show/Quit items.
type Tray struct {
	mu      sync.Mutex
	running bool
	ended   bool // the systray loop cannot be restarted in-process
	end     func()
	icon    []byte
	onShow  func()
	onQuit  func()
	labels  Labels
}

type Labels struct {
	Tooltip string
	Show    string
	Quit    string
}

func NewTray(icon []byte, onShow, onQuit func()) *Tray {
	return &Tray{icon: icon, onShow: onShow, onQuit: onQuit}
}

// Enable starts the tray icon (idempotent).
func (t *Tray) Enable(l Labels) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.running || t.ended {
		return
	}
	t.labels = l
	start, end := systray.RunWithExternalLoop(t.onReady, func() {})
	t.end = end
	t.running = true
	start()
}

func (t *Tray) onReady() {
	if len(t.icon) > 0 {
		systray.SetIcon(t.icon)
	}
	systray.SetTooltip(t.labels.Tooltip)
	show := systray.AddMenuItem(t.labels.Show, t.labels.Show)
	systray.AddSeparator()
	quit := systray.AddMenuItem(t.labels.Quit, t.labels.Quit)
	go func() {
		for {
			select {
			case <-show.ClickedCh:
				if t.onShow != nil {
					t.onShow()
				}
			case <-quit.ClickedCh:
				if t.onQuit != nil {
					t.onQuit()
				}
				return
			}
		}
	}()
}

// Disable removes the tray icon.
func (t *Tray) Disable() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.running {
		return
	}
	t.running = false
	t.ended = true
	if t.end != nil {
		t.end()
	}
}

func (t *Tray) Running() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.running
}

//go:build !windows

package winint

type Labels struct {
	Tooltip string
	Show    string
	Quit    string
}

type Tray struct{}

func NewTray(icon []byte, onShow, onQuit func()) *Tray { return &Tray{} }
func (t *Tray) Enable(Labels)                          {}
func (t *Tray) Disable()                               {}
func (t *Tray) Running() bool                          { return false }

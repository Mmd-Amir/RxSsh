package app

import (
	"rxssh/internal/commands"
	"rxssh/internal/core"
)

type Commands struct{ c *core.Core }

func NewCommands(c *core.Core) *Commands { return &Commands{c: c} }

func (x *Commands) List() ([]commands.Command, error) {
	out, err := x.c.Commands.List(x.c.Ctx())
	return out, wire(err)
}

func (x *Commands) Save(cmd commands.Command) (commands.Command, error) {
	out, err := x.c.Commands.Save(x.c.Ctx(), cmd)
	return out, wire(err)
}

func (x *Commands) Delete(id int64) error { return wire(x.c.Commands.Delete(x.c.Ctx(), id)) }

func (x *Commands) Duplicate(id int64, suffix string) (commands.Command, error) {
	out, err := x.c.Commands.Duplicate(x.c.Ctx(), id, suffix)
	return out, wire(err)
}

func (x *Commands) SetFlags(id int64, favorite, pinned bool) error {
	return wire(x.c.Commands.SetFlags(x.c.Ctx(), id, favorite, pinned))
}

func (x *Commands) Categories() ([]commands.Category, error) {
	out, err := x.c.Commands.Categories(x.c.Ctx())
	return out, wire(err)
}

func (x *Commands) SaveCategory(cat commands.Category) (commands.Category, error) {
	out, err := x.c.Commands.SaveCategory(x.c.Ctx(), cat)
	return out, wire(err)
}

func (x *Commands) DeleteCategory(id int64) error {
	return wire(x.c.Commands.DeleteCategory(x.c.Ctx(), id))
}

// Rendered is a command ready to send, with any destructive markers.
type Rendered struct {
	Text      string   `json:"text"`
	Dangerous []string `json:"dangerous"`
}

func (x *Commands) Render(body string, values map[string]string) Rendered {
	text := commands.Render(body, values)
	return Rendered{Text: text, Dangerous: commands.Dangerous(text)}
}

// Check flags destructive text (used for pasted multi-line commands too).
func (x *Commands) Check(text string) []string { return commands.Dangerous(text) }

func (x *Commands) RecordRun(id, serverID int64, serverName, rendered string, executed bool) error {
	return wire(x.c.Commands.RecordRun(x.c.Ctx(), id, serverID, serverName, rendered, executed))
}

func (x *Commands) Runs(limit int) ([]commands.Run, error) {
	out, err := x.c.Commands.Runs(x.c.Ctx(), limit)
	return out, wire(err)
}

func (x *Commands) ClearRuns() error { return wire(x.c.Commands.ClearRuns(x.c.Ctx())) }

func (x *Commands) Export(path string) (int, error) {
	n, err := x.c.Commands.Export(x.c.Ctx(), path)
	return n, wire(err)
}

func (x *Commands) Import(path string) (int, error) {
	n, err := x.c.Commands.Import(x.c.Ctx(), path)
	return n, wire(err)
}

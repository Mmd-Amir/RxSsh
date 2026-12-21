package app

import (
	"rxssh/internal/cloudsync"
	"rxssh/internal/core"
	"rxssh/supabase"
)

type Cloud struct {
	c *core.Core
	s *cloudsync.Service
}

func (c *Cloud) Configure(projectURL, key string) (cloudsync.Status, error) {
	out, err := c.s.Configure(c.c.Ctx(), projectURL, key)
	return out, wire(err)
}

func (c *Cloud) SetupSQL() string {
	return supabase.SetupSQL
}

func NewCloud(c *core.Core) *Cloud {
	return &Cloud{c: c, s: cloudsync.New(c.DB, c.Servers)}
}

func (c *Cloud) Status() (cloudsync.Status, error) {
	out, err := c.s.State(c.c.Ctx())
	return out, wire(err)
}

func (c *Cloud) SignUp(email, password string) error {
	return wire(c.s.SignUp(c.c.Ctx(), email, password))
}

func (c *Cloud) SignIn(email, password string) (cloudsync.Status, error) {
	out, err := c.s.SignIn(c.c.Ctx(), email, password)
	return out, wire(err)
}

func (c *Cloud) SignOut() error {
	return wire(c.s.SignOut(c.c.Ctx()))
}

func (c *Cloud) SyncNow(phrase, resolution string) (cloudsync.Result, error) {
	out, err := c.s.Sync(c.c.Ctx(), phrase, resolution)
	return out, wire(err)
}

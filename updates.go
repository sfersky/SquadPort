package main

import (
	"context"
	"errors"
	"time"

	"squadport/internal/update"
)

type updateView struct {
	Transfer       update.Progress
	Percent        int
	Current        update.Info
	Phase, Message string
	Automatic      bool
	Plan           update.Plan
}
type updateState struct {
	status   updateView
	dir, key string
	fetch    update.Fetcher
	source   update.Source
	launch   func(update.Source, string) error
}

func (c *client) initUpdates(dir string, get update.Fetcher) error {
	info, e := update.Installed(dir)
	if e != nil {
		return e
	}
	c.up = updateState{dir: dir, key: update.PublisherKey, fetch: get, status: updateView{Current: info, Automatic: !c.data.NoAutoUpdate, Phase: "idle"}}
	return nil
}

// Network and file I/O happen outside the client lock. On completion, save
// the key into the newest profile, including any room changes in the meantime.
func (c *client) checkUpdates() error {
	u := &c.up
	if u.status.Phase == "checking" {
		return errors.New("Проверка уже идёт.")
	}
	if u.status.Phase == "installing" || u.status.Phase == "downloading" {
		return errors.New("Идёт установка.")
	}
	prev := c.data.Channel
	u.status.Phase = "checking"
	u.status.Message = ""
	u.status.Plan = update.Plan{}
	u.status.Transfer = update.Progress{}
	u.status.Percent = 0
	u.source = update.Source{}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
		defer cancel()
		plan, src, err := update.Discover(ctx, u.dir, prev, u.key, u.fetch)
		c.Lock()
		defer c.Unlock()
		if errors.Is(err, update.ErrNoRelease) {
			u.status.Phase = "unpublished"
			return
		}
		if err != nil {
			u.status.Phase = "error"
			u.status.Message = err.Error()
			return
		}
		if src.Link() != c.data.Channel {
			p := c.data
			p.Channel = src.Link()
			if c.save(p) != nil {
				u.status.Phase = "error"
				u.status.Message = "Не удалось сохранить ключ издателя. Проверьте доступ к профилю Windows."
				return
			}
		}
		u.source = src
		u.status.Plan = plan
		if plan.Newer {
			u.status.Phase = "available"
		} else {
			u.status.Phase = "current"
		}
	}()
	return nil
}
func (c *client) setAutomatic(value string) error {
	if value != "on" && value != "off" {
		return errors.New("Проверьте настройку обновлений.")
	}
	p := c.data
	p.NoAutoUpdate = value == "off"
	if e := c.save(p); e != nil {
		return errors.New("Не удалось сохранить настройки обновлений.")
	}
	c.up.status.Automatic = !p.NoAutoUpdate
	return nil
}
func (c *client) installUpdate(digest string) error {
	u := c.up.status
	if c.active != "" {
		return errors.New("Сначала отключитесь от комнаты.")
	}
	s := c.up.source
	if c.up.launch == nil || u.Phase != "available" || !u.Plan.Newer || digest != u.Plan.Digest || s.Repo != update.Repository || s.Key != c.up.key || s.Link() != c.data.Channel {
		return errors.New("Снова проверьте наличие обновлений.")
	}
	if e := c.up.launch(s, digest); e != nil {
		return e
	}
	c.up.status.Phase = "downloading"
	c.up.status.Percent = 0
	c.up.status.Transfer = update.Progress{Total: u.Plan.Total}
	return nil
}

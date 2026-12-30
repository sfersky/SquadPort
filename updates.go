package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"time"

	"squadport/internal/update"
)

//go:embed release.json
var builtInfo []byte

type updateView struct {
	Transfer       update.Progress
	Percent        int
	Current        update.Info
	Phase, Message string
	Automatic      bool
	Plan           update.Plan
}
type updateState struct {
	status     updateView
	generation uint64
	cancel     context.CancelFunc
	dir, key   string
	fetch      update.Fetcher
	source     update.Source
	launch     func(update.Source, string) error
}

func (c *client) initUpdates(dir string, get update.Fetcher) error {
	info, e := update.Installed(dir)
	if e != nil {
		return e
	}
	// Updaters before 0.1.0.5 only preserved the Russian notes.
	var bundled update.Info
	if len(info.NotesEN) == 0 && json.Unmarshal(builtInfo, &bundled) == nil && bundled.Version == info.Version && bundled.Preview == info.Preview {
		info.NotesEN = bundled.NotesEN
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
	prev, previews := c.data.Channel, c.data.Previews
	u.generation++
	generation := u.generation
	u.status.Phase = "checking"
	u.status.Message = ""
	u.status.Plan = update.Plan{}
	u.status.Transfer = update.Progress{}
	u.status.Percent = 0
	u.source = update.Source{}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	u.cancel = cancel
	go func() {
		defer cancel()
		plan, src, err := update.DiscoverChannel(ctx, u.dir, prev, u.key, u.fetch, previews)
		c.Lock()
		defer c.Unlock()
		if generation != u.generation {
			return
		}
		u.cancel = nil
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
	if u.Plan.Preview != "" && !c.data.Previews || c.up.launch == nil || u.Phase != "available" || !u.Plan.Newer || digest != u.Plan.Digest || s.Repo != update.Repository || s.Key != c.up.key || s.Link() != c.data.Channel {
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

// Called under the profile lock. A stale release must never reappear after opt-out.
func (c *client) switchChannel() {
	u := &c.up
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
	}
	u.generation++
	u.source = update.Source{}
	u.status = updateView{Phase: "idle", Current: u.status.Current, Automatic: u.status.Automatic}
	if u.fetch != nil {
		_ = c.checkUpdates()
	}
}

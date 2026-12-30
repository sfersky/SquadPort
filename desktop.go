package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

const donationURL = "https://donatty.com/squadport"
const projectURL = "https://github.com/sfersky/SquadPort"

// The web page can request only these two destinations. It cannot supply URLs.
func linkFor(id string) string {
	switch id {
	case "donate":
		return donationURL
	case "project":
		return projectURL
	}
	return ""
}

type desktop struct {
	systemEnglish          bool
	languageChanged        func(bool)
	startup, tray, updated bool
	setStartup             func(bool) error
	open                   func(string) error
	notify                 func(string, string)
}
type desktopView struct {
	Language                                string
	English, Previews, Motion               bool
	Startup, Notify, Tray, Compact, Updated bool
	Notice                                  string
	Serial                                  int
}
type membership struct {
	current map[string]string
	missing map[string]bool
}

func (m *membership) observe(s state, english bool) string {
	if s.IP == "" || (s.Phase != "ready" && s.Phase != "waiting") {
		return ""
	}
	now := map[string]string{}
	for _, p := range s.Peers {
		if p.IP != "" && p.IP != s.IP {
			now[p.IP] = p.Name
		}
	}
	if m.current == nil {
		// A room may be full when we join. Use the first snapshot as a baseline.
		m.current = now
		m.missing = map[string]bool{}
		return ""
	}
	var arrived, left []string
	for ip, name := range now {
		if old, ok := m.current[ip]; !ok {
			arrived = append(arrived, name)
		} else if old != name {
			left = append(left, old)
			arrived = append(arrived, name)
		}
		delete(m.missing, ip)
		m.current[ip] = name
	}
	for ip, name := range m.current {
		if _, ok := now[ip]; ok {
			continue
		}
		// Ignore a single missing poll, e.g. when switching the route to a peer.
		if !m.missing[ip] {
			m.missing[ip] = true
			continue
		}
		left = append(left, name)
		delete(m.current, ip)
		delete(m.missing, ip)
	}
	var notes []string
	for i, names := range [][]string{arrived, left} {
		if len(names) == 0 {
			continue
		}
		for j, name := range names {
			if name == "" {
				names[j] = memberName(english)
			}
		}
		sort.Strings(names)
		label := []string{"В комнате", "Вышли из комнаты"}[i]
		if len(names) == 1 {
			if i == 0 {
				label = "Подключение"
			} else {
				label = "Отключение"
			}
		}
		more := "%s и ещё %d"
		if english {
			label = messageEN(label)
			more = messageEN(more)
		}
		text := strings.Join(names, ", ")
		if len(names) > 3 {
			text = fmt.Sprintf(more, strings.Join(names[:2], ", "), len(names)-2)
		}
		notes = append(notes, label+" · "+text)
	}
	return strings.Join(notes, "  /  ")
}
func (c *client) observe(s state) {
	change := c.members.observe(s, c.english())
	if change == "" || c.data.Muted {
		return
	}
	_, r := c.find(c.active)
	c.serial++
	c.notice = change
	if c.os.notify != nil {
		c.os.notify(r.Name, change)
	}
}
func (c *client) desktopView() desktopView {
	return desktopView{English: c.english(), Language: c.data.Language, Motion: !c.data.NoMotion, Previews: c.data.Previews, Updated: c.os.updated, Compact: c.data.Compact, Startup: c.os.startup, Tray: c.os.tray, Notify: !c.data.Muted, Serial: c.serial, Notice: c.notice}
}
func (c *client) setStartup(value string) error {
	if (value != "on" && value != "off") || c.os.setStartup == nil {
		return errors.New("Настройка автозапуска недоступна.")
	}
	if e := c.os.setStartup(value == "on"); e != nil {
		return errors.New("Windows не удалось изменить настройку автозапуска.")
	}
	c.os.startup = value == "on"
	return nil
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type hubPrefs struct {
	Detect, Share, SkipMC, SkipTerraria, NoRetry, NoNew, NoDrop bool
	Launcher, Path, Instance, Version                           string
}
type identity struct {
	Alias string
	Star  bool
}
type resource struct {
	Kind, Title, Version, Share string
	Port                        int
	Started                     int64
}
type card struct {
	resource
	IP, Owner, ID string
	Own, Auto     bool
}
type memberStats struct {
	History []float64
	Since   int64
	Device  string
}
type dashboardView struct {
	Detected                        []resource
	Options                         hubPrefs
	Modes                           map[string]string
	Identities                      map[string]identity
	Favorites                       map[string]bool
	Stats                           map[string]memberStats
	Cards                           []card
	Found                           map[string]string
	Started                         int64
	Rx, Tx, Down, Up                uint64
	Feed, Internet, Adapter, Module string
	Conflict                        bool
}
type hub struct {
	dashboardView
	my      []resource
	auto    []resource
	remotes map[string]remote
	lastRaw [2]uint64
	lastAt  time.Time
}
type remote struct {
	Items []resource
	ID    string
	At    time.Time
	Stamp int64
}
type appHooks struct {
	detect      func(string, hubPrefs) ([]resource, map[int]bool, error)
	counters    func(string) ([2]uint64, bool)
	launch      func(card, hubPrefs) error
	diagnostics func(string) (string, string, bool)
}

var gameVersion = regexp.MustCompile("^[0-9A-Za-z._+-]{0,40}$")

func validMode(m string) bool { return m == "game" || m == "work" || m == "all" }
func modeOf(p prefs, id string) string {
	if m := p.Modes[id]; validMode(m) {
		return m
	}
	return "all"
}
func allowed(m, k string) bool {
	switch k {
	case "minecraft", "terraria", "game":
		return m != "work"
	case "rdp", "smb", "http", "https", "tcp":
		return m != "game"
	}
	return false
}
func validResource(x resource) bool {
	if x.Port < 1 || x.Port > 65535 || !validName(x.Title, 32) || !gameVersion.MatchString(x.Version) || !allowed("all", x.Kind) {
		return false
	}
	if x.Kind == "smb" {
		return x.Port == 445 && validName(x.Share, 48) && !strings.HasSuffix(x.Share, ".") && x.Share != ".." && x.Share != "."
	}
	return x.Share == ""
}
func (x resource) key() string  { return x.Kind + "-" + strconv.Itoa(x.Port) + "-" + x.Share }
func (x card) endpoint() string { return net.JoinHostPort(x.IP, strconv.Itoa(x.Port)) }
func (c *client) tip(ru, en string) error {
	if c.english() {
		return errors.New(en)
	}
	return errors.New(ru)
}
func changed[T any](m map[string]T, k string, v T) map[string]T {
	n := maps.Clone(m)
	if n == nil {
		n = map[string]T{}
	}
	n[k] = v
	return n
}
func (c *client) updateHub(p *prefs, q request) (bool, error) {
	bad := c.tip("Проверьте параметры и подключение к комнате.", "Check your settings and room connection.")
	if len(q.Value) > 1024 || len(q.Other) > 2048 {
		return false, bad
	}
	id := q.Value
	h := &c.hub
	switch q.Op {
	case "nas":
		var n struct{ Host, Title, Share string }
		if id != c.active || id == "" || modeOf(*p, id) == "game" || json.Unmarshal([]byte(q.Other), &n) != nil {
			return false, bad
		}
		r := resource{Kind: "smb", Title: n.Title, Share: n.Share, Port: 445}
		addr := net.ParseIP(n.Host)
		if !validResource(r) || addr.To4() == nil || !addr.IsPrivate() || addr.String() != n.Host || len(p.Storage[id]) >= 16 {
			return false, bad
		}
		for _, item := range p.Storage[id] {
			if item.IP == n.Host && item.Share == n.Share {
				return false, c.tip("Эта папка уже добавлена.", "This folder is already saved.")
			}
		}
		p.Storage = changed(p.Storage, id, append(slices.Clone(p.Storage[id]), card{r, n.Host, "NAS", "nas-" + gen(10), false, false}))
		return true, nil
	case "forgetNAS":
		for i, n := range p.Storage[c.active] {
			if n.ID == id {
				p.Storage = changed(p.Storage, c.active, slices.Delete(slices.Clone(p.Storage[c.active]), i, i+1))
				p.Favorites = maps.Clone(p.Favorites)
				delete(p.Favorites, id)
				return true, nil
			}
		}
		return false, bad
	case "mode":
		if i, _ := c.find(id); i < 0 || !validMode(q.Other) || id == c.active {
			return false, bad
		}
		p.Modes = changed(p.Modes, id, q.Other)
		return true, nil
	case "hub":
		var x hubPrefs
		if json.Unmarshal([]byte(q.Other), &x) != nil || len(x.Instance) > 120 || len(x.Path) > 512 || strings.ContainsAny(x.Path, "\r\n\x00") || !gameVersion.MatchString(x.Version) || x.Instance != "" && !validName(x.Instance, 100) {
			return false, bad
		}
		if !slices.Contains([]string{"", "prism", "multi", "poly", "lunar", "legacy", "tl", "sjmc"}, x.Launcher) {
			return false, bad
		}
		if c.active != "" && x.NoRetry != p.Options.NoRetry {
			return false, c.tip("Отключитесь для изменения автоподключения.", "Disconnect before changing automatic reconnect.")
		}
		p.Options = x
		return true, nil
	case "identity":
		var x identity
		if !c.knownDevice(id) || json.Unmarshal([]byte(q.Other), &x) != nil || x.Alias != "" && !validName(x.Alias, 32) {
			return false, bad
		}
		if _, ok := p.Identities[id]; !ok && len(p.Identities) >= 500 {
			return false, bad
		}
		p.Identities = changed(p.Identities, id, x)
		if !x.Star && x.Alias == "" {
			delete(p.Identities, id)
		}
		return true, nil
	case "unpublish":
		for i, r := range h.my {
			if r.key() == id {
				h.my = slices.Delete(h.my, i, i+1)
				return false, nil
			}
		}
		return false, bad
	case "publish":
		var r resource
		if id != c.active || id == "" || c.live.Phase != "ready" || json.Unmarshal([]byte(q.Other), &r) != nil || !validResource(r) || !allowed(modeOf(*p, id), r.Kind) {
			return false, bad
		}
		if c.hooks.detect != nil {
			_, ports, err := c.hooks.detect(c.live.IP, hubPrefs{})
			if err != nil || !ports[r.Port] {
				return false, c.tip("Этот порт не открыт на вашем ПК. Сначала запустите службу или откройте мир для сети.", "This port is not listening on your PC. Start the service or open the world to LAN first.")
			}
		}
		for _, prev := range h.my {
			if r.key() == prev.key() {
				return false, c.tip("Этот ресурс уже опубликован.", "This resource is already shared.")
			}
		}
		if len(h.my) >= 6 {
			return false, c.tip("Можно опубликовать до 6 ресурсов.", "You can publish up to six resources.")
		}
		r.Started = time.Now().Unix()
		h.my = append(h.my, r)
		return false, nil
	case "favorite", "use":
		for _, x := range c.hubSnapshot().Cards {
			if x.ID != id || x.Own {
				continue
			}
			if q.Op == "favorite" {
				if !p.Favorites[id] && len(p.Favorites) >= 300 {
					return false, bad
				}
				p.Favorites = changed(p.Favorites, id, true)
				if c.data.Favorites[id] {
					delete(p.Favorites, id)
				}
				return true, nil
			}
			if c.hooks.launch == nil || q.Other != x.endpoint() || (!c.currentPeer(x.IP) && !strings.HasPrefix(x.ID, "nas-")) || c.live.Phase != "ready" {
				return false, bad
			}
			opt := p.Options
			if opt.Path == "" {
				opt.Path = c.launchers[opt.Launcher]
			}
			if err := c.hooks.launch(x, opt); err != nil {
				return false, c.tip("Не удалось открыть. Проверьте путь, профиль и версию или скопируйте адрес.", "Unable to open. Check the path, instance and version, or copy the address.")
			}
			return false, nil
		}
		return false, c.tip("Ресурс больше недоступен.", "This resource is no longer available.")
	}
	return false, bad
}
func (c *client) currentPeer(ip string) bool {
	if strings.HasSuffix(ip, ".0") || strings.HasSuffix(ip, ".255") || c.active == "" || ip == c.live.IP || c.live.Stale || c.live.Conflict {
		return false
	}
	i, r := c.find(c.active)
	if i < 0 || net.ParseIP(ip).To4() == nil || !strings.HasPrefix(ip, (session{Key: r.Key}).subnet()) {
		return false
	}
	for _, p := range c.live.Peers {
		if p.IP == ip {
			return true
		}
	}
	return false
}
func (c *client) knownDevice(id string) bool {
	for _, s := range c.hub.Stats {
		if s.Device == id && id != "" {
			return true
		}
	}
	_, ok := c.data.Identities[id]
	return ok
}
func (c *client) localList() []resource {
	h := &c.hub
	m := modeOf(c.data, c.active)
	l := slices.Clone(h.my)
	opt := c.data.Options
	if m != "work" && opt.Detect && opt.Share {
		for _, a := range h.auto {
			if a.Kind == "minecraft" && opt.SkipMC || a.Kind == "terraria" && opt.SkipTerraria {
				continue
			}
			if !slices.ContainsFunc(l, func(r resource) bool { return r.key() == a.key() }) {
				l = append(l, a)
			}
		}
	}
	return l
}
func (c *client) hubSnapshot() dashboardView {
	h := &c.hub
	v := h.dashboardView
	v.Options = c.data.Options
	if v.Options.Detect && modeOf(c.data, c.active) != "work" {
		v.Detected = slices.Clone(h.auto)
	}
	v.Modes = c.data.Modes
	v.Identities = c.data.Identities
	v.Favorites = c.data.Favorites
	v.Found = c.launchers
	v.Stats = maps.Clone(h.Stats)
	v.Cards = nil
	for _, a := range c.localList() {
		v.Cards = append(v.Cards, card{a, c.live.IP, c.data.Nick, a.key(), true, a.Started > 0 && slices.Contains(h.auto, a) && !slices.Contains(h.my, a)})
	}
	if c.live.Phase != "ready" {
		return v
	}
	for _, p := range c.live.Peers {
		r, ok := h.remotes[p.IP]
		if !ok || time.Since(r.At) > 12*time.Second || !c.currentPeer(p.IP) {
			continue
		}
		for _, a := range r.Items {
			if allowed(modeOf(c.data, c.active), a.Kind) {
				v.Cards = append(v.Cards, card{a, p.IP, p.Name, c.active + "." + r.ID + "." + a.key(), false, false})
			}
		}
	}
	// Only bookmarks created locally can reference a private address outside the overlay.
	if modeOf(c.data, c.active) != "game" {
		v.Cards = append(v.Cards, c.data.Storage[c.active]...)
	}
	slices.SortStableFunc(v.Cards, func(a, b card) int {
		if v.Favorites[a.ID] == v.Favorites[b.ID] {
			return 0
		}
		if v.Favorites[a.ID] {
			return -1
		}
		return 1
	})
	return v
}
func (c *client) track(s state) {
	h := &c.hub
	if (s.Phase == "retry" && c.live.Phase != "retry" || s.Phase == "error" && c.hub.Started != 0) && !c.data.Options.NoDrop {
		if s.Phase == "error" {
			c.alert("Связь потеряна.", "Connection lost.")
		} else {
			c.alert("Связь потеряна. Переподключение…", "Connection lost. Reconnecting…")
		}
	}
	if s.Phase != "ready" || s.Stale {
		return
	}
	if h.Started == 0 {
		h.Started = time.Now().Unix()
	}
	fresh := map[string]memberStats{}
	for _, p := range s.Peers {
		stats := h.Stats[p.IP]
		if stats.Since == 0 {
			stats.Since = time.Now().Unix()
		}
		stats.Device = c.active + ".ip." + p.IP
		if x, ok := h.remotes[p.IP]; ok && time.Since(x.At) < 12*time.Second {
			stats.Device = c.active + "." + x.ID
		}
		if f, e := strconv.ParseFloat(p.Ping, 64); e == nil && f >= 0 && f < 60000 && !math.IsNaN(f) {
			stats.History = append(slices.Clone(stats.History), f)
			if len(stats.History) > 32 {
				stats.History = stats.History[1:]
			}
		}
		fresh[p.IP] = stats
	}
	h.Stats = fresh
	for ip := range h.remotes {
		if _, ok := fresh[ip]; !ok {
			delete(h.remotes, ip)
		}
	}
}
func (c *client) alert(ru, en string) {
	if c.english() {
		ru = en
	}
	_, r := c.find(c.active)
	c.serial++
	c.notice = ru
	if c.os.notify != nil {
		c.os.notify(r.Name, ru)
	}
}
func (h *hub) sample(count [2]uint64, now time.Time) {
	h.Down, h.Up = 0, 0
	if dt := now.Sub(h.lastAt).Seconds(); !h.lastAt.IsZero() && dt > 0 && count[0] >= h.lastRaw[0] && count[1] >= h.lastRaw[1] {
		rx, tx := count[0]-h.lastRaw[0], count[1]-h.lastRaw[1]
		h.Rx += rx
		h.Tx += tx
		h.Down = uint64(float64(rx) / dt)
		h.Up = uint64(float64(tx) / dt)
	}
	h.lastRaw = count
	h.lastAt = now
}
func (c *client) diagnose() {
	c.diagID++
	id := c.diagID
	ip := c.live.IP
	c.hub.Module = "checking"
	c.hub.Adapter = "checking"
	c.hub.Internet = "checking"
	c.hub.Conflict = false
	go func() {
		a, m, b := "idle", "idle", false
		if c.hooks.diagnostics != nil {
			a, m, b = c.hooks.diagnostics(ip)
		}
		online := "unknown"
		if checkInternet() {
			online = "ok"
		}
		c.Lock()
		defer c.Unlock()
		if c.diagID == id {
			c.hub.Adapter, c.hub.Module, c.hub.Conflict, c.hub.Internet = a, m, b, online
		}
	}()
}
func checkInternet() bool {
	d, e := net.DialTimeout("tcp4", "github.com:443", 3500*time.Millisecond)
	if e != nil {
		return false
	}
	d.Close()
	return true
}
func (c *client) report() string {
	h := c.hub
	return fmt.Sprintf("SquadPort %s · Windows x64\nPhase = %s\nInternet (GitHub) = %s\nAdapter = %s\nModule = %s\nVirtual IP assigned = %t\nIP conflict = %t\nMembers = %d\nDiscovery = %s\nRetry = %d\n", c.up.status.Current.Tag(), c.live.Phase, h.Internet, h.Adapter, h.Module, c.live.IP != "", h.Conflict || c.live.Conflict, len(c.live.Peers), h.Feed, c.live.Attempt) + nodeReport(c.checks)
}
func nodeReport(l []nodeCheck) string {
	var s strings.Builder
	for i, n := range l {
		fmt.Fprintf(&s, "Node %d = %s (%d ms)\n", i+1, n.Status, n.Millis)
	}
	return s.String()
}

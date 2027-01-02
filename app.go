package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"maps"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const prefix = "SP1-"

type room struct{ Name, Key string }
type prefs struct {
	Storage            map[string][]card
	Options            hubPrefs
	Modes              map[string]string
	DeviceIDs          map[string]string
	Identities         map[string]identity
	Favorites          map[string]bool
	Language           string
	NoMotion, Previews bool
	Channel            string
	NoAutoUpdate       bool
	Muted              bool
	Compact            bool
	Nick, Node         string
	Rooms              []room
}
type request struct{ Op, Value, Other string }
type session struct{ Key, Nick, Node string }
type peer struct{ IP, Name, Mode, Ping, Loss string }
type state struct {
	Attempt            int
	Stale, Conflict    bool
	Phase, IP, Problem string
	Peers              []peer
}
type tile struct{ ID, Name string }
type view struct {
	Hub                                dashboardView
	Report                             string
	Desktop                            desktopView
	Updates                            updateView
	ErrorRoom                          string
	Nick, Node, Active, Selected, Code string
	Rooms                              []tile
	AutoNodes                          []string
	Checks                             []nodeCheck
	CheckFor                           string
	Live                               state
}
type client struct {
	hub       hub
	hooks     appHooks
	launchers map[string]string
	diagID    uint64
	os        desktop
	members   membership
	serial    int
	notice    string
	sync.Mutex
	up        updateState
	errorRoom string
	data      prefs
	checks    []nodeCheck
	checkID   uint64
	checkFor  string
	active    string
	live      state
	epoch     int
	stop      func()
	path      string
	seal      func([]byte) ([]byte, error)
	run       func(session, func(state), <-chan struct{})
}

func gen(n int) string    { b := make([]byte, n); rand.Read(b); return hex.EncodeToString(b) }
func (r room) id() string { return r.Key[:16] }
func validName(s string, n int) bool {
	if strings.TrimSpace(s) != s || s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > n || strings.HasPrefix(s, "-") {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !strings.ContainsRune(" _-.", r) {
			return false
		}
	}
	return true
}

var hostname = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func validNode(s string) bool {
	h, p, e := net.SplitHostPort(s)
	if e != nil || len(h) > 253 {
		return false
	}
	v, e := strconv.Atoi(p)
	if e != nil || v < 1 || v > 65535 || strconv.Itoa(v) != p {
		return false
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.To4() != nil && !ip.IsUnspecified() && !ip.IsMulticast() && !ip.IsLinkLocalUnicast()
	}
	for _, l := range strings.Split(h, ".") {
		if !hostname.MatchString(l) {
			return false
		}
	}
	return strings.Contains(h, ".")
}
func validSession(s session) bool {
	k, e := hex.DecodeString(s.Key)
	return e == nil && len(k) == 24 && validName(s.Nick, 18) && validChoice(s.Node)
}
func invitation(r room) string {
	data, _ := hex.DecodeString(r.Key)
	data = append(data, []byte(r.Name)...)
	data = binary.BigEndian.AppendUint32(data, crc32.ChecksumIEEE(data))
	return prefix + base64.RawURLEncoding.EncodeToString(data)
}
func decodeInvite(raw string) (room, error) {
	bad := errors.New("Проверьте код. Скопируйте его целиком, начиная с SP1-.")
	raw = strings.TrimSpace(raw)
	if len(raw) > 230 || !strings.HasPrefix(raw, prefix) {
		return room{}, bad
	}
	b, e := base64.RawURLEncoding.Strict().DecodeString(raw[len(prefix):])
	if e != nil || len(b) < 29 {
		return room{}, bad
	}
	p := b[:len(b)-4]
	if binary.BigEndian.Uint32(b[len(p):]) != crc32.ChecksumIEEE(p) || !validName(string(p[24:]), 32) {
		return room{}, bad
	}
	return room{string(p[24:]), hex.EncodeToString(p[:24])}, nil
}
func (c *client) save(d prefs) error {
	b, e := json.Marshal(d)
	if e != nil {
		return e
	}
	b, e = c.seal(b)
	if e != nil {
		return e
	}
	tmp, e := os.CreateTemp(filepath.Dir(c.path), "profile-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(b)
	ec := tmp.Close()
	if e != nil {
		return e
	}
	if ec != nil {
		return ec
	}
	if e = os.Rename(tmp.Name(), c.path); e != nil {
		return e
	}
	c.data = d
	return nil
}
func (c *client) find(id string) (int, room) {
	for i, r := range c.data.Rooms {
		if r.id() == id {
			return i, r
		}
	}
	return -1, room{}
}
func (c *client) disconnect() {
	c.epoch++
	c.diagID++
	c.hub = hub{}
	if c.stop != nil {
		c.stop()
		c.stop = nil
	}
	c.active = ""
	c.members = membership{}
	c.notice = ""
	c.errorRoom = ""
	c.live = state{Phase: "off"}
}
func (c *client) snapshot() view {
	v := view{Hub: c.hubSnapshot(), Desktop: c.desktopView(), Updates: c.up.status, ErrorRoom: c.errorRoom, Active: c.active, Nick: c.data.Nick, Node: c.data.Node, Rooms: []tile{}, Live: c.live, AutoNodes: targets(defaultNode), Checks: append([]nodeCheck(nil), c.checks...), CheckFor: c.checkFor}
	for _, r := range c.data.Rooms {
		v.Rooms = append(v.Rooms, tile{r.id(), r.Name})
	}
	if v.Desktop.English {
		v.Live.Problem = messageEN(v.Live.Problem)
		v.Updates.Message = messageEN(v.Updates.Message)
	}
	v.Live.Peers = append([]peer(nil), v.Live.Peers...)
	for i := range v.Live.Peers {
		p := &v.Live.Peers[i]
		if p.Name == "" {
			p.Name = memberName(v.Desktop.English)
		}
		if v.Desktop.English {
			p.Mode = messageEN(p.Mode)
		}
	}
	return v
}
func (c *client) action(q request) (resultView view, resultErr error) {
	c.Lock()
	defer c.Unlock()
	defer func() {
		if resultErr != nil && c.english() {
			resultErr = errors.New(messageEN(resultErr.Error()))
		}
	}()
	fail := func(msg string) (view, error) { return view{}, errors.New(msg) }
	v := strings.TrimSpace(q.Value)
	var focus, code string
	p := c.data
	p.Rooms = append([]room(nil), p.Rooms...)
	mutate := false
	switch q.Op {
	case "status", "report":
	case "diagnose":
		if !slices.ContainsFunc(c.checks, func(n nodeCheck) bool { return n.Status == "checking" }) && c.hub.Module != "checking" {
			c.startCheck(p.Node)
			c.diagnose()
		}
	case "nas", "forgetNAS", "hub", "mode", "publish", "unpublish", "use", "identity", "favorite":
		var e error
		mutate, e = c.updateHub(&p, q)
		if e != nil {
			return view{}, e
		}
	case "open":
		url := linkFor(v)
		if url == "" || c.os.open == nil || c.os.open(url) != nil {
			return fail("Не удалось открыть ссылку в браузере.")
		}
	case "startup":
		if err := c.setStartup(v); err != nil {
			return view{}, err
		}
	case "language":
		if v != "auto" && v != "ru" && v != "en" {
			return fail("Проверьте параметры приложения.")
		}
		if v == "auto" {
			v = ""
		}
		p.Language = v
		mutate = p.Language != c.data.Language
	case "motion", "previews":
		if v != "on" && v != "off" {
			return fail("Проверьте параметры приложения.")
		}
		if q.Op == "motion" {
			p.NoMotion = v == "off"
			mutate = p.NoMotion != c.data.NoMotion
		} else {
			if c.up.status.Phase == "installing" || c.up.status.Phase == "downloading" {
				return fail("Дождитесь окончания обновления.")
			}
			p.Previews = v == "on"
			mutate = p.Previews != c.data.Previews
		}
	case "sidebar":
		if v != "compact" && v != "full" {
			return fail("Проверьте режим меню.")
		}
		p.Compact = v == "compact"
		mutate = p.Compact != c.data.Compact
	case "notify":
		if v != "on" && v != "off" {
			return fail("Проверьте настройку уведомлений.")
		}
		p.Muted = v == "off"
		mutate = true
	case "rename":
		i, r := c.find(v)
		if i < 0 {
			return fail("Такой комнаты нет.")
		}
		name := strings.TrimSpace(q.Other)
		if !validName(name, 32) {
			return fail("Название должно содержать от 1 до 32 символов. Допустимы буквы, цифры, пробелы, точка, дефис и _.")
		}
		p.Rooms[i].Name = name
		mutate = r.Name != name
		focus = r.id()
	case "autoUpdate":
		if err := c.setAutomatic(v); err != nil {
			return view{}, err
		}
	case "updates":
		if err := c.checkUpdates(); err != nil {
			return view{}, err
		}
	case "install":
		if err := c.installUpdate(v); err != nil {
			return view{}, err
		}
	case "dismiss":
		if c.live.Phase == "error" {
			c.disconnect()
		}
	case "check":
		node := normalizeNode(v)
		if !validChoice(node) {
			return fail("Проверьте адрес узла или выберите автоматический режим.")
		}
		for _, check := range c.checks {
			if check.Status == "checking" {
				return fail("Проверка уже идёт.")
			}
		}
		c.startCheck(node)
	case "create", "join":
		var r room
		kind := q.Other
		if kind == "" {
			kind = "all"
		}
		if q.Op == "create" {
			if !validName(v, 32) {
				return fail("Название — от 1 до 32 символов. Используйте буквы, цифры, пробелы, точку, дефис или _.")
			}
			r = room{v, gen(24)}
		} else {
			kind = "all"
			if raw, meta, has := strings.Cut(v, "~"); has {
				v = raw
				kind = meta
			}
			rr, e := decodeInvite(v)
			if e != nil {
				return view{}, e
			}
			r = rr
		}
		if !validMode(kind) {
			return fail("Проверьте параметры приложения.")
		}
		focus = r.id()
		if i, old := c.find(focus); i >= 0 {
			if old.Key != r.Key {
				return fail("Комната с таким идентификатором уже существует.")
			}
		} else {
			if len(p.Rooms) >= 40 {
				return fail("Сохранено 40 комнат. Сначала удалите ненужную.")
			}
			p.Rooms = append([]room{r}, p.Rooms...)
			p.Modes = changed(p.Modes, focus, kind)
			mutate = true
		}
	case "invite", "remove", "connect":
		i, r := c.find(v)
		if i < 0 {
			return fail("Такой комнаты нет.")
		}
		if q.Op == "invite" {
			code = invitation(r)
			if m := modeOf(p, v); m != "all" {
				code += "~" + m
			}
			break
		}
		if q.Op == "remove" {
			if c.active == v {
				return fail("Сначала отключитесь от комнаты.")
			}
			if c.errorRoom == v {
				c.disconnect()
			}
			p.Rooms = append(p.Rooms[:i], p.Rooms[i+1:]...)
			p.Storage = maps.Clone(p.Storage)
			delete(p.Storage, v)
			p.Modes = maps.Clone(p.Modes)
			delete(p.Modes, v)
			p.DeviceIDs = maps.Clone(p.DeviceIDs)
			delete(p.DeviceIDs, v)
			p.Identities = maps.Clone(p.Identities)
			p.Favorites = maps.Clone(p.Favorites)
			for k := range p.Identities {
				if strings.HasPrefix(k, v+".") {
					delete(p.Identities, k)
				}
			}
			for k := range p.Favorites {
				if strings.HasPrefix(k, v+".") {
					delete(p.Favorites, k)
				}
			}
			mutate = true
			break
		}
		if c.up.status.Phase == "installing" || c.up.status.Phase == "downloading" {
			return fail("Дождитесь окончания обновления.")
		}
		if c.active != "" {
			return fail("Сначала отключитесь от текущей комнаты.")
		}
		s := session{r.Key, p.Nick, p.Node}
		if !validSession(s) {
			return fail("Проверьте имя и узел в настройках.")
		}
		if p.DeviceIDs[v] == "" {
			p.DeviceIDs = changed(p.DeviceIDs, v, gen(10))
			if c.save(p) != nil {
				return fail("Профиль не сохранён. Проверьте доступ к папке приложения.")
			}
		}
		c.diagID++
		c.hub = hub{remotes: map[string]remote{}}
		c.epoch++
		epoch := c.epoch
		cancel := make(chan struct{})
		c.stop = func() { close(cancel) }
		c.members = membership{}
		c.notice = ""
		c.active = v
		c.errorRoom = ""
		c.live = state{Phase: "starting"}
		if c.hooks.detect != nil {
			go c.exchange(s, epoch, cancel)
		}
		go c.run(s, func(st state) {
			c.Lock()
			defer c.Unlock()
			if c.epoch == epoch {
				c.track(st)
				c.live = st
				if !st.Stale {
					c.observe(st)
				}
				if st.Phase == "error" {
					if c.stop != nil {
						c.stop()
					}
					c.diagID++
					c.hub = hub{}
					c.errorRoom = v
					c.active = ""
					c.stop = nil
					c.epoch++
				}
			}
		}, cancel)
	case "stop":
		c.disconnect()
	case "settings":
		if c.active != "" {
			return fail("Сначала отключитесь от комнаты.")
		}
		if !validName(v, 18) {
			return fail("Введите имя от 1 до 18 символов без спецсимволов.")
		}
		node := normalizeNode(q.Other)
		if retired(node) {
			return fail("Адрес устарел. Выберите автоматический режим.")
		}
		if !validChoice(node) {
			return fail("Укажите домен или IPv4 и порт, например " + targets(defaultNode)[0])
		}
		p.Nick = v
		p.Node = node
		mutate = true
	default:
		return fail("Команда не поддерживается.")
	}
	if mutate {
		if e := c.save(p); e != nil {
			return fail("Профиль не сохранён. Проверьте доступ к папке приложения.")
		}
	}
	if mutate && q.Op == "language" {
		c.notice = ""
		if c.os.languageChanged != nil {
			c.os.languageChanged(c.english())
		}
	}
	if mutate && q.Op == "previews" {
		c.switchChannel()
	}
	result := c.snapshot()
	if q.Op == "report" {
		result.Report = c.report()
	}
	result.Selected = focus
	result.Code = code
	return result, nil
}
func openClient(path string, seal, unseal func([]byte) ([]byte, error)) (*client, error) {
	c := &client{path: path, seal: seal, data: prefs{Nick: native("Игрок-") + gen(2), Node: defaultNode}, live: state{Phase: "off"}}
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return c, c.save(c.data)
	}
	if e != nil {
		return nil, e
	}
	plain, e := unseal(b)
	if e != nil {
		return nil, e
	}
	if json.Unmarshal(plain, &c.data) != nil {
		return nil, fmt.Errorf("invalid profile")
	}
	// Keep the rooms and the user-selected node when upgrading from v0.1.0.
	migrate := retired(c.data.Node)
	if migrate {
		c.data.Node = defaultNode
	}
	if !validChoice(c.data.Node) || !validName(c.data.Nick, 18) || len(c.data.Rooms) > 40 {
		return nil, fmt.Errorf("invalid profile")
	}
	for _, r := range c.data.Rooms {
		if !validName(r.Name, 32) || !validSession(session{r.Key, c.data.Nick, c.data.Node}) {
			return nil, fmt.Errorf("invalid room")
		}
	}
	if migrate {
		return c, c.save(c.data)
	}
	return c, nil
}

package main

import (
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func rcClient(t *testing.T) *client {
	t.Helper()
	c, e := openClient(filepath.Join(t.TempDir(), "rooms.dat"), same, same)
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func rcAct(t *testing.T, c *client, op, value, other string) view {
	t.Helper()
	v, e := c.action(request{op, value, other})
	if e != nil {
		t.Fatal(op, e)
	}
	return v
}
func rcReject(t *testing.T, c *client, op, value, other string) {
	t.Helper()
	if _, e := c.action(request{op, value, other}); e == nil {
		t.Fatal("unexpected success", op)
	}
}
func TestRoomTypes(t *testing.T) {
	for _, m := range []string{"work", "game", "all"} {
		a, b := rcClient(t), rcClient(t)
		id := rcAct(t, a, "create", "Room", m).Selected
		raw := rcAct(t, a, "invite", id, "").Code
		r := rcAct(t, b, "join", raw, "")
		if r.Selected != id || r.Hub.Modes[id] != m {
			t.Fatal(m)
		}
		if m == "all" {
			if _, e := decodeInvite(raw); e != nil {
				t.Fatal("legacy SP1")
			}
		}
		rcReject(t, b, "join", raw+"~anything", "")
		rcAct(t, b, "mode", id, "game")
		saved, e := openClient(b.path, same, same)
		if e != nil || modeOf(saved.data, id) != "game" {
			t.Fatal(e)
		}
		rcAct(t, saved, "remove", id, "")
		if len(saved.data.Modes) != 0 {
			t.Fatal("retained after remove")
		}
	}
}
func TestWatchdogLossAndTimeout(t *testing.T) {
	var g watchdog
	start := time.Now()
	ready := state{IP: "10.99.0.4", Phase: "ready", Peers: []peer{{IP: "10.99.0.2"}}}
	g.step(start, ready, true)
	now := start.Add(time.Hour)
	if s, r := g.step(now, state{Phase: "address"}, true); r != "" || s.Phase != "address" {
		t.Fatal(s, r)
	}
	if _, r := g.step(now.Add(49*time.Second), state{Phase: "address"}, true); r == "" {
		t.Fatal("IP timeout")
	}
	now = now.Add(time.Minute)
	g.step(now, ready, true)
	if s, r := g.step(now.Add(time.Second), state{}, false); !s.Stale || len(s.Peers) != 1 || r != "" {
		t.Fatal("temporary RPC error")
	}
	if _, r := g.step(now.Add(20*time.Second), state{}, false); r == "" {
		t.Fatal("RPC timeout")
	}
	waiting := state{IP: ready.IP, Phase: "waiting"}
	if s, _ := g.step(now.Add(21*time.Second), waiting, true); !s.Stale || len(s.Peers) != 1 {
		t.Fatal("peer blink")
	}
	if s, _ := g.step(now.Add(40*time.Second), waiting, true); s.Stale || s.Problem == "" {
		t.Fatal("no warning")
	}
	if _, r := g.step(now.Add(61*time.Second), waiting, true); r == "" {
		t.Fatal("unbounded wait")
	}
	if _, r := g.step(now.Add(62*time.Second), ready, true); r != "" {
		t.Fatal(r)
	}
}
func TestDuplicateVirtualIP(t *testing.T) {
	s, e := parsePeers([]byte("[{\"cost\":\"Local\",\"ipv4\":\"10.98.3.8\"},{\"cost\":\"p2p\",\"ipv4\":\"10.98.3.8\"}]"), "10.98.3.")
	if e != nil || !s.Conflict {
		t.Fatal(s, e)
	}
}
func TestSessionEnvelope(t *testing.T) {
	a := roomCipher(gen(24))
	now := time.Now()
	ip := "10.99.1.1"
	x := advertisement{gen(10), now.UnixMilli(), []resource{{Kind: "minecraft", Title: "MC", Port: 51272, Started: now.Unix()}}}
	b := sealAd(a, ip, x)
	if got, ok := readAd(a, ip, b, now); !ok || got.Items[0] != x.Items[0] {
		t.Fatal("round trip")
	}
	if _, ok := readAd(a, "10.99.1.2", b, now); ok {
		t.Fatal("wrong peer")
	}
	if _, ok := readAd(a, ip, b, now.Add(time.Minute)); ok {
		t.Fatal("expired")
	}
	if _, ok := readAd(roomCipher(gen(24)), ip, b, now); ok {
		t.Fatal("wrong room")
	}
	b[2] ^= 127
	if _, ok := readAd(a, ip, b, now); ok {
		t.Fatal("damaged")
	}
	for _, z := range []resource{{Kind: "run", Title: "run", Port: 123}, {Kind: "smb", Title: "Test", Share: "..", Port: 445}, {Kind: "rdp", Title: "Bad", Port: 0}, {Kind: "minecraft", Title: "MC", Version: "--bad value", Port: 25565}, {Kind: "smb", Title: "Net", Port: 445, Share: "server/dir"}, {Kind: "http", Title: "Web", Port: 65536}} {
		if validResource(z) {
			t.Fatal(z)
		}
	}
}
func TestLiveRoomPolicy(t *testing.T) {
	c := rcClient(t)
	id := rcAct(t, c, "create", "Team", "work").Selected
	_, r := c.find(id)
	ip := (session{Key: r.Key}).subnet()
	c.active = id
	c.live = state{Phase: "ready", IP: ip + "1", Peers: []peer{{IP: ip + "2", Name: "Bob", Ping: "17"}}}
	now := time.Now()
	game := resource{Kind: "minecraft", Title: "MC", Port: 52345, Started: now.Unix()}
	desk := resource{Kind: "rdp", Title: "Office", Port: 3389, Started: now.Unix()}
	c.hub.remotes = map[string]remote{ip + "2": {[]resource{game, desk}, gen(10), now, 1}}
	c.hub.auto = []resource{game}
	c.data.Options = hubPrefs{Detect: true, Share: true}
	c.track(c.live)
	gv, _ := json.Marshal(game)
	dv, _ := json.Marshal(desk)
	rcReject(t, c, "publish", id, string(gv))
	h := rcAct(t, c, "publish", id, string(dv)).Hub
	if len(h.Cards) != 2 || len(h.Detected) != 0 {
		t.Fatal(h)
	}
	for _, x := range h.Cards {
		if x.Kind != "rdp" {
			t.Fatal(x)
		}
	}
	rcAct(t, c, "unpublish", desk.key(), "")
	h = rcAct(t, c, "status", "", "").Hub
	key := h.Cards[0].ID
	rcAct(t, c, "favorite", key, "")
	rcAct(t, c, "identity", h.Stats[ip+"2"].Device, "{\"Alias\":\"Office\",\"Star\":true}")
	opened := 0
	c.hooks.launch = func(x card, o hubPrefs) error { opened++; return nil }
	rcReject(t, c, "use", key, "127.0.0.1:3389")
	rcAct(t, c, "use", key, ip+"2:3389")
	c.live.Stale = true
	rcReject(t, c, "use", key, ip+"2:3389")
	c.live.Stale = false
	c.live.Peers = nil
	rcReject(t, c, "use", key, ip+"2:3389")
	if opened != 1 {
		t.Fatal("unexpected launch")
	}
	report := rcAct(t, c, "report", "", "").Report
	for _, str := range []string{ip, r.Key, id, "Bob", "Office", c.data.Nick} {
		if strings.Contains(report, str) {
			t.Fatal("leak in report")
		}
	}
	c.disconnect()
	if len(c.hubSnapshot().Cards) != 0 {
		t.Fatal("cards after stop")
	}
}
func TestLaunchTargets(t *testing.T) {
	x := card{IP: "10.98.3.2", resource: resource{Kind: "minecraft", Title: "MC", Port: 51324}}
	for _, k := range []string{"prism", "multi", "poly", "legacy", "lunar", "sjmc"} {
		s, e := joinSpec(x, hubPrefs{Launcher: k, Instance: "Test", Version: "1.21.1"})
		if e != nil || !strings.Contains(strings.Join(s.Args, " "), strconv.Itoa(x.Port)) {
			t.Fatal(k, s, e)
		}
	}
	s, e := joinSpec(x, hubPrefs{Launcher: "legacy", Version: "1.12.2"})
	if e != nil || !slices.Contains(s.Args, "--server 10.98.3.2 --port 51324") {
		t.Fatal(s, e)
	}
	x.Kind = "smb"
	x.Port = 445
	x.Share = "Projects"
	s, e = joinSpec(x, hubPrefs{})
	if e != nil || s.Args[0] != "\\\\10.98.3.2\\Projects" {
		t.Fatal(s, e)
	}
	x.IP = "example.org"
	if _, e = joinSpec(x, hubPrefs{}); e == nil {
		t.Fatal("untrusted destination")
	}
}
func TestCounterReset(t *testing.T) {
	h := hub{}
	a := time.Now()
	h.sample([2]uint64{9000, 4000}, a)
	h.sample([2]uint64{9500, 5000}, a.Add(time.Second))
	h.sample([2]uint64{100, 500}, a.Add(2*time.Second))
	if h.Rx != 500 || h.Tx != 1000 || h.Up != 0 || h.Down != 0 {
		t.Fatal(h)
	}
}
func TestLoopbackDiscovery(t *testing.T) {
	// Two local test sockets emulate one room datagram. No public traffic.
	recv, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer recv.Close()
	from, e := net.DialUDP("udp4", nil, recv.LocalAddr().(*net.UDPAddr))
	if e != nil {
		t.Fatal(e)
	}
	defer from.Close()
	c := roomCipher(gen(24))
	ip := "10.68.4.1"
	now := time.Now()
	for _, port := range []int{52115, 52413} {
		m := advertisement{gen(10), now.UnixMilli(), []resource{{Title: "World", Kind: "minecraft", Port: port, Started: now.Unix()}}}
		if _, e := from.Write(sealAd(c, ip, m)); e != nil {
			t.Fatal(e)
		}
		recv.SetReadDeadline(time.Now().Add(time.Second))
		raw := make([]byte, 4097)
		n, _, e := recv.ReadFromUDP(raw)
		if e != nil {
			t.Fatal(e)
		}
		got, ok := readAd(c, ip, raw[:n], now)
		if !ok || got.Items[0].Port != port {
			t.Fatal("port changed")
		}
		t.Log(fmt.Sprintf("received session port %d", port))
	}
}
func TestPrivateStorageBookmarks(t *testing.T) {
	c := rcClient(t)
	id := rcAct(t, c, "create", "Team", "work").Selected
	c.active = id
	c.live.Phase = "ready"
	rcReject(t, c, "nas", id, `{"Host":"example.org","Title":"NAS","Share":"Data"}`)
	rcReject(t, c, "nas", id, `{"Host":"192.168.1.12","Title":"NAS","Share":"../bad"}`)
	v := rcAct(t, c, "nas", id, `{"Host":"192.168.1.12","Title":"NAS","Share":"Data"}`)
	if len(c.localList()) != 0 || len(v.Hub.Cards) != 1 {
		t.Fatal("NAS must stay local")
	}
	x := v.Hub.Cards[0]
	var called bool
	c.hooks.launch = func(item card, options hubPrefs) error {
		called = item.IP == "192.168.1.12" && item.Share == "Data"
		return nil
	}
	rcAct(t, c, "use", x.ID, x.endpoint())
	if !called {
		t.Fatal("bookmark unavailable")
	}
	rcAct(t, c, "forgetNAS", x.ID, "")
	rcReject(t, c, "use", x.ID, x.endpoint())
}

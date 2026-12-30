package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopAndRoomNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rooms.dat")
	c, e := openClient(path, same, same)
	if e != nil {
		t.Fatal(e)
	}
	act := func(op, v, n string) view {
		t.Helper()
		x, e := c.action(request{op, v, n})
		if e != nil {
			t.Fatal(e)
		}
		return x
	}
	fail := func(op, v, n string) {
		t.Helper()
		if _, e := c.action(request{op, v, n}); e == nil {
			t.Fatal("unexpected success", op)
		}
	}
	id := act("create", "А", "").Selected
	old := act("invite", id, "").Code
	c.active = id
	fail("rename", id, "")
	fail("rename", id, "<script>")
	fail("rename", id, strings.Repeat("X", 33))
	fail("rename", "missing", "X")
	v := act("rename", id, "  Моя команда  ")
	if v.Selected != id || v.Active != id || v.Rooms[0].Name != "Моя команда" {
		t.Fatal(v)
	}
	a, _ := decodeInvite(old)
	b, _ := decodeInvite(act("invite", id, "").Code)
	if b.Name != "Моя команда" || a.Key != b.Key {
		t.Fatal("changed credentials")
	}
	if v = act("join", old, ""); len(v.Rooms) != 1 || v.Rooms[0].Name != b.Name {
		t.Fatal("old invitation")
	}
	if v.Desktop.Startup || !v.Desktop.Notify {
		t.Fatal("defaults")
	}
	var on bool
	c.os.setStartup = func(v bool) error { on = v; return nil }
	if !act("startup", "on", "").Desktop.Startup || !on {
		t.Fatal("startup")
	}
	c.os.setStartup = func(bool) error { return errors.New("denied") }
	fail("startup", "off", "")
	if !c.os.startup {
		t.Fatal("registry state lost")
	}
	act("notify", "off", "")
	restored, e := openClient(path, same, same)
	if e != nil || !restored.data.Muted || restored.data.Rooms[0] != b {
		t.Fatal("profile")
	}
	var opened string
	c.os.open = func(url string) error { opened = url; return nil }
	act("open", "donate", "")
	if opened != "https://donatty.com/squadport" {
		t.Fatal(opened)
	}
	act("open", "project", "")
	if opened != "https://github.com/sfersky/SquadPort" {
		t.Fatal(opened)
	}
	fail("open", "file:///tmp/test", "")
}
func TestMembershipChanges(t *testing.T) {
	c := &client{}
	calls := 0
	c.os.notify = func(string, string) { calls++ }
	alice := peer{Name: "Аня", IP: "10.1.1.2"}
	bob := peer{Name: "Борис", IP: "10.1.1.3"}
	report := func(n int, pp ...peer) {
		t.Helper()
		c.observe(state{IP: "10.1.1.1", Phase: "ready", Peers: pp})
		if calls != n {
			t.Fatal("events", calls, c.notice)
		}
	}
	report(0, alice)
	report(1, alice, bob)
	report(1, bob, alice)
	report(1, bob)
	c.observe(state{Phase: "starting"})
	report(1, alice, bob)
	report(1, alice)
	report(2, alice)
	if !strings.Contains(c.notice, "Борис") {
		t.Fatal(c.notice)
	}
	c.data.Muted = true
	report(2, alice, bob)
	c.data.Muted = false
	report(2, alice, bob)
	c.disconnect()
	report(2, bob)
}

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"squadport/internal/update"
	"strings"
	"testing"
	"time"
)

func TestPreferencesAndLanguage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rooms.dat")
	c, e := openClient(path, same, same)
	if e != nil {
		t.Fatal(e)
	}
	c.os.systemEnglish = true
	changed := 0
	c.os.languageChanged = func(en bool) { changed++ }
	call := func(op, v string) view {
		t.Helper()
		x, e := c.action(request{Op: op, Value: v})
		if e != nil {
			t.Fatal(op, e)
		}
		return x
	}
	d := call("status", "").Desktop
	if !d.Motion || !d.English || d.Previews || d.Language != "" {
		t.Fatal(d)
	}
	call("create", "Напрямую")
	call("motion", "off")
	call("language", "ru")
	call("previews", "on")
	if _, e = c.action(request{Op: "join", Value: "bad"}); e == nil || !strings.Contains(e.Error(), "Проверьте") {
		t.Fatal(e)
	}
	call("language", "en")
	if _, e = c.action(request{Op: "join", Value: "bad"}); e == nil || !strings.Contains(e.Error(), "Check") {
		t.Fatal(e)
	}
	c.live = state{Phase: "ready", IP: "10.1.1.1", Peers: []peer{{IP: "10.1.1.2", Name: "Участник", Mode: "Напрямую"}}}
	c.observe(state{IP: c.live.IP, Phase: "ready"})
	c.observe(c.live)
	v := call("status", "")
	if v.Live.Peers[0].Mode != "Direct" || c.live.Peers[0].Mode != "Напрямую" || v.Desktop.Notice != "Joined · Участник" || changed != 2 {
		t.Fatal(v)
	}
	c, e = openClient(path, same, same)
	if e != nil {
		t.Fatal(e)
	}
	v = call("status", "")
	if v.Rooms[0].Name != "Напрямую" || v.Desktop.Motion || !v.Desktop.Previews || !v.Desktop.English {
		t.Fatal(v)
	}
	if call("language", "auto").Desktop.English {
		t.Fatal("automatic language ignored")
	}
	for _, op := range []string{"language", "previews", "motion"} {
		if _, e := c.action(request{Op: op, Value: "bad"}); e == nil {
			t.Fatal(op)
		}
	}
	c.up.status.Phase = "downloading"
	if _, e := c.action(request{Op: "previews", Value: "off"}); e == nil {
		t.Fatal("changed channel while installing")
	}
}

func TestPreviewToggleCancelsOldCheck(t *testing.T) {
	dir := t.TempDir()
	var info update.Info
	if json.Unmarshal(builtInfo, &info) != nil {
		t.Fatal("missing bundled release")
	}
	info.NotesEN = nil
	b, _ := json.Marshal(info)
	if e := os.WriteFile(filepath.Join(dir, update.Marker), b, 0600); e != nil {
		t.Fatal(e)
	}
	c, e := openClient(filepath.Join(dir, "profile"), same, same)
	if e != nil {
		t.Fatal(e)
	}
	started, cancelled := make(chan struct{}), make(chan struct{})
	e = c.initUpdates(dir, func(ctx context.Context, addr string, n int64) ([]byte, error) {
		if addr == update.Latest {
			return nil, update.ErrNoRelease
		}
		if addr != update.ReleaseList {
			t.Error(addr)
		}
		close(started)
		<-ctx.Done()
		close(cancelled)
		return nil, ctx.Err()
	})
	if e != nil || len(c.up.status.Current.NotesEN) == 0 {
		t.Fatal("missing translated notes after upgrade", e)
	}
	if _, e = c.action(request{Op: "previews", Value: "on"}); e != nil {
		t.Fatal(e)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("preview check did not start")
	}
	if _, e = c.action(request{Op: "previews", Value: "off"}); e != nil {
		t.Fatal(e)
	}
	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("preview check not cancelled")
	}
	for until := time.Now().Add(time.Second); time.Now().Before(until); {
		v, _ := c.action(request{Op: "status"})
		if v.Updates.Phase == "unpublished" && !v.Desktop.Previews {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("stale update result")
}

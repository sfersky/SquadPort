package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"squadport/internal/update"
)

func TestUpdateControlsAndProfile(t *testing.T) {
	dir, next := t.TempDir(), t.TempDir()
	write := func(dir, n, b string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, n), []byte(b), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(dir, update.Marker, "{\"Version\":\"0.1.0.1\",\"Notes\":[\"initial\"]}")
	write(next, update.Marker, "{\"Version\":\"0.1.0.2\",\"Notes\":[\"changed UI\"]}")
	for _, name := range update.Names {
		write(dir, name, "initial")
		write(next, name, "initial")
	}
	write(next, "ui.html", "new")
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	src := update.Source{Repo: update.Repository, Key: hex.EncodeToString(pub)}
	manifest, err := update.Sign(next, src.Repo, priv)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "rooms.dat")
	c, err := openClient(path, same, same)
	if err != nil {
		t.Fatal(err)
	}
	fetch := func(_ context.Context, address string, limit int64) ([]byte, error) {
		if address != update.Latest || limit != 65536 {
			t.Error("wrong endpoint")
		}
		return manifest, nil
	}
	if err = c.initUpdates(dir, fetch); err != nil {
		t.Fatal(err)
	}
	c.up.key = src.Key
	act := func(op, input string) view {
		t.Helper()
		v, e := c.action(request{Op: op, Value: input})
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	fail := func(op, input string) {
		t.Helper()
		if _, e := c.action(request{Op: op, Value: input}); e == nil {
			t.Fatalf("expected rejection %s", op)
		}
	}
	if !act("status", "").Updates.Automatic {
		t.Fatal("automatic checks should be enabled by default")
	}
	fail("autoUpdate", "invalid")
	fail("channel", "https://github.com/test/SquadPort")
	roomID := act("create", "Тест").Selected
	if act("autoUpdate", "off").Updates.Automatic {
		t.Fatal("switch failed")
	}
	act("updates", "")
	var status updateView
	for until := time.Now().Add(4 * time.Second); time.Now().Before(until); {
		status = act("status", "").Updates
		if status.Phase != "checking" {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if status.Phase != "available" || status.Plan.Total != 3 || len(status.Plan.Files) != 1 || status.Plan.Digest != update.Hash(manifest) {
		t.Fatal(status)
	}
	restored, e := openClient(path, same, same)
	if e != nil {
		t.Fatal(e)
	}
	if !restored.data.NoAutoUpdate || restored.data.Channel != src.Link() || len(restored.data.Rooms) != 1 || restored.data.Rooms[0].id() != roomID {
		t.Fatal("channel lost or profile changed")
	}
	calls := 0
	c.up.launch = func(s update.Source, id string) error {
		calls++
		if s != src || id != update.Hash(manifest) {
			t.Fatal("different release approved")
		}
		return nil
	}
	c.active = roomID
	fail("install", status.Plan.Digest)
	c.active = ""
	fail("install", "stale")
	if calls != 0 {
		t.Fatal("premature launch")
	}
	act("install", status.Plan.Digest)
	fail("install", status.Plan.Digest)
	if calls != 1 {
		t.Fatal("wrong number of launches")
	}
	if !act("autoUpdate", "on").Updates.Automatic {
		t.Fatal("enable checks")
	}
	restored, e = openClient(path, same, same)
	if e != nil || restored.data.NoAutoUpdate || restored.data.Channel != src.Link() || len(restored.data.Rooms) != 1 {
		t.Fatal("lost settings")
	}
}
func TestFirstCheckNoRelease(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, update.Marker), []byte("{\"Version\":\"0.1.0.2\",\"Notes\":[\"initial\"]}"), 0600); err != nil {
		t.Fatal(err)
	}
	c, e := openClient(filepath.Join(dir, "profile"), same, same)
	if e != nil {
		t.Fatal(e)
	}
	if e = c.initUpdates(dir, func(context.Context, string, int64) ([]byte, error) { return nil, update.ErrNoRelease }); e != nil {
		t.Fatal(e)
	}
	if _, e = c.action(request{Op: "updates"}); e != nil {
		t.Fatal(e)
	}
	for until := time.Now().Add(4 * time.Second); time.Now().Before(until); {
		v, e := c.action(request{Op: "status"})
		if e != nil {
			t.Fatal(e)
		}
		if v.Updates.Phase == "unpublished" && !v.Updates.Plan.Newer && c.data.Channel == "" {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("wrong status on an empty repository")
}

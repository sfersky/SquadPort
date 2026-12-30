package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"os"
	"path/filepath"
	"squadport/internal/update"
	"strings"
	"testing"
)

func TestConsecutiveReleases(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	in := filepath.Join(dir, "input")
	if err := os.Mkdir(in, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, s string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(in, name), []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	read := func(name string) string {
		t.Helper()
		b, e := os.ReadFile(filepath.Join(dir, name))
		if e != nil {
			t.Fatal(e)
		}
		return strings.TrimSpace(string(b))
	}
	for _, n := range update.Names {
		write(n, "same-"+n)
	}
	write("ui.html", "__CAPABILITY__")
	repo := update.Repository
	var link string
	pub, priv, e := ed25519.GenerateKey(nil)
	if e != nil {
		t.Fatal(e)
	}
	expected := hex.EncodeToString(pub)
	keyDir := filepath.Join(home, ".squadport-signing")
	keyPath := filepath.Join(keyDir, "publisher.seed")
	write(update.Marker, `{"Version":"0.1.0.3","Notes":["Test"]}`)
	if makeRelease(dir, repo, update.PublisherKey) == nil {
		t.Fatal("missing seed accepted")
	}
	if _, e := os.Stat(keyPath); !os.IsNotExist(e) {
		t.Fatal("created a new key")
	}
	if e := os.Mkdir(keyDir, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(keyPath, priv.Seed(), 0600); e != nil {
		t.Fatal(e)
	}
	if makeRelease(dir, repo, update.PublisherKey) == nil {
		t.Fatal("wrong publisher accepted")
	}
	for _, ver := range []string{"0.1.0.1", "0.1.0.2"} {
		write(update.Marker, "{\"Version\":\""+ver+"\",\"Notes\":[\"UI\"]}")
		write("ui.html", "__CAPABILITY__ "+ver)
		if ver == "0.1.0.2" {
			write("SquadPort-Setup-0.1.0.2-x64.exe", "MZ"+string(bytes.Repeat([]byte{1}, 1024)))
		}
		if e := makeRelease(dir, repo, expected); e != nil {
			t.Fatal(e)
		}
		if makeRelease(dir, repo, expected) == nil {
			t.Fatal("overwriting a release")
		}
		folder := filepath.Join(dir, "release-v"+ver)
		contents, e := os.ReadDir(folder)
		want := 5
		if ver == "0.1.0.2" {
			want = 6
		}
		if e != nil || len(contents) != want || read("tag.txt") != "v"+ver {
			t.Fatal("unexpected output")
		}
		for _, n := range append([]string{update.Manifest}, update.Names...) {
			if _, e = os.Stat(filepath.Join(folder, n)); e != nil {
				t.Fatal(e)
			}
		}
		get := func(_ context.Context, addr string, limit int64) ([]byte, error) {
			return os.ReadFile(filepath.Join(folder, filepath.Base(addr)))
		}
		plan, s, e := update.Discover(context.Background(), in, link, expected, get)
		if e != nil || s.Repo != repo || link != "" && s.Link() != link {
			t.Fatal("key changed", e)
		}
		link = s.Link()
		if e != nil || plan.Newer || plan.Version != ver {
			t.Fatal(plan, e)
		}
	}

	write(update.Marker, `{"Version":"0.1.1.0","Preview":"rc.1","Notes":["Тест"],"NotesEN":["Test"]}`)
	if e := makeRelease(dir, repo, expected); e != nil {
		t.Fatal(e)
	}
	if read("tag.txt") != "v0.1.1-rc.1" || !strings.Contains(read("notes.txt"), "Test") {
		t.Fatal("preview metadata")
	}
	if _, e := os.Stat(filepath.Join(dir, "release-v0.1.1-rc.1", update.Manifest)); e != nil {
		t.Fatal(e)
	}
}

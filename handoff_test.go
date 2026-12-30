package main

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"squadport/internal/update"
)

func TestSidebarPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	for i, op := range []string{"compact", "full", "bad"} {
		a, e := openClient(path, same, same)
		if e != nil {
			t.Fatal(e)
		}
		if a.snapshot().Desktop.Compact != (i == 1) {
			t.Fatal("preference lost")
		}
		if i == 0 {
			if _, e = a.action(request{Op: "create", Value: "Команда"}); e != nil {
				t.Fatal(e)
			}
		}
		if len(a.data.Rooms) != 1 {
			t.Fatal("rooms lost")
		}
		_, e = a.action(request{Op: "sidebar", Value: op})
		if (e != nil) != (op == "bad") {
			t.Fatal(e)
		}
	}
}

func TestFinishWindow(t *testing.T) {
	for _, test := range []struct{ name, sequence string }{{"exit", "unlock"}, {"error", "commit unlock"}, {"success", "commit unlock restart"}, {"startError", "commit unlock restart"}} {
		t.Run(test.name, func(t *testing.T) {
			var got []string
			var commit func() error
			if test.name != "exit" {
				commit = func() error {
					got = append(got, "commit")
					if test.name == "error" {
						return errors.New("cancelled")
					}
					return nil
				}
			}
			err := finishWindow(commit, func() { got = append(got, "unlock") }, func() error {
				got = append(got, "restart")
				if test.name == "startError" {
					return errors.New("fail")
				}
				return nil
			})
			if (err != nil) != (test.name == "error" || test.name == "startError") || strings.Join(got, " ") != test.sequence {
				t.Fatal(err, got)
			}
		})
	}
}

func TestLocalUpdateHandoff(t *testing.T) {
	for _, mode := range []string{"success", "preview", "cancel", "wrongAsset", "wrongPublisher", "postInstallChange", "downloadFailed", "noExitAck", "wrongVersion", "metadataOnly"} {
		t.Run(mode, func(t *testing.T) {
			old, next := t.TempDir(), t.TempDir()
			put := func(dir, n string, b []byte) {
				t.Helper()
				if e := os.WriteFile(filepath.Join(dir, n), b, 0600); e != nil {
					t.Fatal(e)
				}
			}
			pub, key, e := ed25519.GenerateKey(nil)
			if e != nil {
				t.Fatal(e)
			}
			s := update.Source{Repo: update.Repository, Key: hex.EncodeToString(pub)}
			for i, dir := range []string{old, next} {
				b, _ := json.Marshal(update.Info{Version: []string{"0.1.0.4", "0.1.0.5"}[i], Notes: []string{"Изменения"}})
				put(dir, update.Marker, b)
				for _, n := range update.Names {
					put(dir, n, []byte(n))
				}
			}
			target := update.Info{Version: "0.1.0.5", Notes: []string{"Изменения"}}
			if mode == "preview" {
				target.Preview = "rc.1"
				target.NotesEN = []string{"Changes"}
				b, _ := json.Marshal(target)
				put(next, update.Marker, b)
			}
			if mode != "metadataOnly" {
				put(next, "SquadPort.exe", []byte(strings.Repeat("client", 100000)))
				put(next, "ui.html", []byte("new"))
			}
			raw, e := update.Sign(next, s.Repo, key)
			if e != nil {
				t.Fatal(e)
			}
			get := func(_ context.Context, addr string, limit int64) ([]byte, error) {
				if mode == "preview" {
					prefix := "https://github.com/" + update.Repository + "/releases/download/v0.1.0.5-rc.1/"
					if !strings.HasPrefix(addr, prefix) {
						t.Fatal(addr)
					}
					if addr == prefix+update.Manifest {
						return raw, nil
					}
				}
				if addr == update.Latest {
					return raw, nil
				}
				if mode == "downloadFailed" {
					return nil, errors.New("offline")
				}
				return os.ReadFile(filepath.Join(next, filepath.Base(addr)))
			}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			digest := update.Hash(raw)
			if mode == "wrongVersion" {
				digest = update.Hash([]byte("previous"))
			}
			b, e := update.DownloadPlan(ctx, old, s, digest, target, get, func(p update.Progress) error {
				if p.Percent() >= 100 {
					t.Fatal("early success")
				}
				if mode == "cancel" {
					return context.Canceled
				}
				return nil
			})
			if mode == "cancel" || mode == "downloadFailed" || mode == "wrongVersion" {
				if e == nil || len(b.Files) != 0 {
					t.Fatal("unexpected package", e)
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if mode == "wrongAsset" {
				b.Files["ui.html"][0] ^= 1
			}
			source := s
			if mode == "wrongPublisher" {
				source = officialSource()
			}
			c, d := net.Pipe()
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer d.Close()
				runInstaller(ctx, d, old, source, func(version string) {
					if version != "0.1.0.5" {
						t.Error(version)
					}
					if mode == "postInstallChange" {
						if os.WriteFile(filepath.Join(old, "ui.html"), []byte("edited"), 0600) != nil {
							t.Error("could not edit test file")
						}
					}
				})
			}()
			defer func() { c.Close(); <-done }()
			complete, e := stageForInstall(c, b, old, s)
			if current, _ := update.Installed(old); current.Version != "0.1.0.4" {
				t.Fatal("committed while window still open")
			}
			if mode == "wrongAsset" || mode == "wrongPublisher" {
				if e == nil || complete != nil {
					t.Fatal("corrupt data accepted")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if mode == "noExitAck" {
				c.Close()
				<-done
				if current, _ := update.Installed(old); current.Version != "0.1.0.4" {
					t.Fatal("no approval")
				}
				return
			}
			started := 0
			e = finishWindow(complete, func() {}, func() error {
				started++
				current, err := update.Installed(old)
				if err != nil || current.Version != "0.1.0.5" || current.Preview != target.Preview {
					t.Fatal("premature restart")
				}
				return nil
			})
			if mode == "postInstallChange" {
				if e == nil || started != 0 {
					t.Fatal("unverified restart")
				}
				return
			}
			if e != nil || started != 1 {
				t.Fatal(e, started)
			}
		})
	}
}

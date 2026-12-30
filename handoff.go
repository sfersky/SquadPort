package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"path/filepath"
	"time"

	"squadport/internal/update"
)

func officialSource() update.Source {
	return update.Source{Repo: update.Repository, Key: update.PublisherKey}
}

func (a *client) transferError(err error) {
	a.Lock()
	defer a.Unlock()
	a.up.status.Phase = "error"
	a.up.status.Message = err.Error()
	a.up.status.Percent = 0
	a.up.status.Transfer = update.Progress{}
}

// Called under the client lock. No network request or UAC prompt holds it.
func (a *client) downloadUpdate(s update.Source, digest string, ready func(update.Bundle)) error {
	dir, get, target := a.up.dir, a.up.fetch, a.up.status.Plan.Info()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		b, err := update.DownloadPlan(ctx, dir, s, digest, target, get, func(p update.Progress) error {
			a.Lock()
			defer a.Unlock()
			a.up.status.Transfer = p
			a.up.status.Percent = p.Percent()
			return ctx.Err()
		})
		if err != nil {
			a.transferError(err)
			return
		}
		a.Lock()
		a.up.status.Transfer = update.Progress{Received: b.Plan.Total, Total: b.Plan.Total}
		a.up.status.Percent = 100
		a.Unlock()
		ready(b)
	}()
	return nil
}

type order struct {
	Digest   string
	Manifest []byte
}
type reply struct {
	Request, Problem, Installed string
	Ready                       bool
}

var transferBroken = errors.New("Не удалось завершить установку. Проверьте версию SquadPort через меню «Пуск».")
var stageBroken = errors.New("Не удалось передать файлы для установки. Повторите проверку обновлений.")

// UI side of the authenticated local pipe. Send only the already verified
// subset of the approved release. Never read a file named by the other end.
func stageForInstall(c net.Conn, b update.Bundle, dir string, s update.Source) (func() error, error) {
	c.SetDeadline(time.Now().Add(2 * time.Minute))
	request, err := json.Marshal(order{b.Plan.Digest, b.Raw})
	if err != nil || len(request) > 128<<10 {
		return nil, stageBroken
	}
	if err = binary.Write(c, binary.BigEndian, uint32(len(request))); err != nil {
		return nil, stageBroken
	}
	if _, err := io.Copy(c, bytes.NewReader(request)); err != nil {
		return nil, stageBroken
	}
	dec := json.NewDecoder(c)
	for i := 0; ; i++ {
		var r reply
		if dec.Decode(&r) != nil {
			return nil, stageBroken
		}
		if r.Problem != "" {
			return nil, errors.New(r.Problem)
		}
		if r.Ready {
			if i != len(b.Plan.Files) || r.Request != "" || r.Installed != "" {
				return nil, stageBroken
			}
			break
		}
		if i >= len(b.Plan.Files) || r.Request != b.Plan.Files[i].Name {
			return nil, stageBroken
		}
		buf := b.Files[r.Request]
		if int64(len(buf)) != b.Plan.Files[i].Size {
			return nil, stageBroken
		}
		if _, err := io.Copy(c, bytes.NewReader(buf)); err != nil {
			return nil, stageBroken
		}
	}
	// This closure is called only after WebView and tray have shut down.
	return func() error {
		defer c.Close()
		c.SetDeadline(time.Now().Add(60 * time.Second))
		if _, err := c.Write([]byte{1}); err != nil {
			return transferBroken
		}
		var r reply
		if dec.Decode(&r) != nil {
			return transferBroken
		}
		if r.Problem != "" {
			return errors.New(r.Problem)
		}
		if r.Installed != b.Plan.Version || r.Request != "" || r.Ready {
			return transferBroken
		}
		// Confirm receipt before the Windows pipe client closes its end.
		_, _ = c.Write([]byte{2})
		return checkInstalled(dir, s, b.Raw, b.Plan.Version)
	}, nil
}

// Recheck the entire on-disk inventory before relaunch, including files
// which did not need downloading.
func checkInstalled(dir string, s update.Source, raw []byte, version string) error {
	inv, e := update.Verify(raw, s)
	if e != nil || inv.Release.Version != version {
		return transferBroken
	}
	info, e := update.Installed(dir)
	if e != nil || info.Version != version || info.Preview != inv.Release.Preview {
		return transferBroken
	}
	pin, e := update.Trusted(dir)
	if e != nil || pin != s.Link() {
		return transferBroken
	}
	for _, f := range inv.Files {
		got, err := update.Inspect(dir, f.Name)
		if err != nil || got != f {
			return errors.New("Проверка установленного файла " + f.Name + " не пройдена. Повторите установку с помощью полного установщика.")
		}
	}
	return nil
}

// Elevated side. The client cannot choose a directory, a program or an
// address. The signed inventory determines file names and read limits.
// Use explicit frame sizes so a partial pipe read cannot shift an asset.
func runInstaller(ctx context.Context, c net.Conn, dir string, s update.Source, onInstalled func(string)) {
	c.SetDeadline(time.Now().Add(2 * time.Minute))
	enc := json.NewEncoder(c)
	var req order
	var length uint32
	if binary.Read(c, binary.BigEndian, &length) != nil || length == 0 || length > 128<<10 {
		return
	}
	frame := make([]byte, length)
	if _, err := io.ReadFull(c, frame); err != nil {
		return
	}
	if json.Unmarshal(frame, &req) != nil || len(req.Manifest) > 65536 || len(req.Digest) != 64 {
		return
	}
	get := func(_ context.Context, addr string, n int64) ([]byte, error) {
		if addr == update.Latest {
			return req.Manifest, nil
		}
		if n < 1 || n > 40<<20 {
			return nil, stageBroken
		}
		if enc.Encode(reply{Request: filepath.Base(addr)}) != nil {
			return nil, stageBroken
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(c, buf); err != nil {
			return nil, stageBroken
		}
		return buf, nil
	}
	err := update.ApplyProgress(ctx, dir, s, req.Digest, get, func(p update.Progress) error {
		if !p.Committing {
			return nil
		}
		c.SetDeadline(time.Now().Add(60 * time.Second))
		if enc.Encode(reply{Ready: true}) != nil {
			return stageBroken
		}
		var ack [1]byte
		if _, err := io.ReadFull(c, ack[:]); err != nil || ack[0] != 1 {
			return errors.New("Установка отменена до замены файлов.")
		}
		return ctx.Err()
	})
	if err != nil {
		enc.Encode(reply{Problem: err.Error()})
		return
	}
	cur, err := update.Installed(dir)
	if err != nil {
		enc.Encode(reply{Problem: err.Error()})
		return
	}
	onInstalled(cur.Version)
	if enc.Encode(reply{Installed: cur.Version}) == nil {
		_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
		var receipt [1]byte
		_, _ = io.ReadFull(c, receipt[:])
	}
}

// Called once, after destroying the window. Keep the instance mutex across
// installation and release it before the new client can request it.
func finishWindow(commit func() error, unlock func(), restart func() error) error {
	if commit == nil {
		unlock()
		return nil
	}
	err := commit()
	unlock()
	if err != nil {
		return err
	}
	if err = restart(); err != nil {
		return errors.New("Обновление установлено. Откройте SquadPort через меню «Пуск».")
	}
	return nil
}

package main

import (
	"context"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"squadport/internal/update"
)

const transferPipe = "\\\\.\\pipe\\SquadPort.transfer."

// Restart from the original account. Only the known local client is launched.
func restartInstalled(dir string) error {
	cmd := exec.Command(filepath.Join(dir, "SquadPort.exe"), "--updated")
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Start the installed updater only on explicit approval. The pipe accepts
// status, never a URL, install directory, command or file supplied by the UI.
func (a *client) beginTransfer(hwnd windows.Handle, exe string, b update.Bundle, finish func(func() error)) error {
	u, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		return e
	}
	id := gen(20)
	acl := "D:P(A;;GA;;;" + u.User.Sid.String() + ")(A;;GA;;;BA)"
	listener, e := winio.ListenPipe(transferPipe+id, &winio.PipeConfig{SecurityDescriptor: acl})
	if e != nil {
		return errors.New("Не удалось создать канал для обновления.")
	}
	dir := filepath.Dir(exe)
	// Full installations include a separate identical copy. Clients upgraded
	// from 0.1.0.2 can also run the updater from the signed client itself.
	helper := filepath.Join(dir, "SPUpdate.exe")
	h, he := update.Inspect(dir, "SPUpdate.exe")
	m, me := update.Inspect(dir, "SquadPort.exe")
	if he != nil || me != nil || h.SHA256 != m.SHA256 {
		helper = exe
	}
	if e = windows.ShellExecute(hwnd, wide("runas"), wide(helper), wide("--apply "+id), wide(dir), windows.SW_SHOWNORMAL); e != nil {
		listener.Close()
		return errors.New("Запуск обновления отменён. Текущая версия сохранена.")
	}
	go func() {
		defer listener.Close()
		fail := func(msg string) { a.transferError(errors.New(msg)) }
		timer := time.AfterFunc(30*time.Second, func() { listener.Close() })
		conn, err := listener.Accept()
		timer.Stop()
		if err != nil {
			fail("Модуль обновления не ответил.")
			return
		}
		if !sameProgram(conn, helper, false) {
			conn.Close()
			fail("Не удалось подтвердить модуль обновления.")
			return
		}
		complete, err := stageForInstall(conn, b, dir, officialSource())
		if err != nil {
			conn.Close()
			a.transferError(err)
			return
		}
		a.Lock()
		a.up.status.Phase = "installing"
		a.Unlock()
		// The actual commit is gated by window destruction, never by a timer.
		finish(complete)
	}()
	return nil
}

func applyTransfer(exe, id string) {
	if _, err := hex.DecodeString(id); err != nil || len(id) != 40 || !windows.GetCurrentProcessToken().IsElevated() {
		return
	}
	base, e := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if e != nil {
		return
	}
	dir := filepath.Join(base, "SquadPort")
	mainExe := filepath.Join(dir, "SquadPort.exe")
	if !strings.EqualFold(exe, mainExe) && !strings.EqualFold(exe, filepath.Join(dir, "SPUpdate.exe")) {
		return
	}
	c, err := winio.DialPipe(transferPipe+id, nil)
	if err != nil {
		return
	}
	defer c.Close()
	if !sameProgram(c, mainExe, true) {
		return
	}
	lock, e := windows.CreateMutex(nil, false, wide("Global\\SquadPort.Update.v1"))
	if lock != 0 {
		defer windows.CloseHandle(lock)
	}
	if e != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	runInstaller(ctx, c, dir, officialSource(), func(version string) {
		k, e := registry.OpenKey(registry.LOCAL_MACHINE, "Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\SquadPort", registry.SET_VALUE|registry.WOW64_64KEY)
		if e == nil {
			_ = k.SetStringValue("DisplayVersion", version)
			k.Close()
		}
	})
}
func isTransfer() bool { return len(os.Args) == 3 && os.Args[1] == "--apply" }

package main

import (
	"errors"
	"fmt"
	wv "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"squadport/internal/update"
	"strings"
	"unsafe"
)

func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func warn(s string)         { windows.MessageBox(0, wide(native(s)), wide("SquadPort"), 0x30) }
func crypt(b []byte, seal bool) ([]byte, error) {
	if len(b) == 0 || len(b) > 1<<20 {
		return nil, errors.New("invalid data")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	out := windows.DataBlob{}
	var e error
	if seal {
		e = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		e = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if e != nil {
		return nil, e
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...), nil
}
func main() {
	runtime.LockOSThread()
	lang, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	systemEnglish := lang != 0 && lang&0x3ff != 0x19
	nativeEnglish.Store(systemEnglish)
	if windows.SetDefaultDllDirectories(windows.LOAD_LIBRARY_SEARCH_DEFAULT_DIRS) != nil {
		warn("Не удалось настроить загрузку компонентов Windows.")
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dir := filepath.Dir(exe)
	if isTransfer() {
		applyTransfer(exe, os.Args[2])
		return
	}
	if !strings.EqualFold(filepath.Base(exe), "SquadPort.exe") {
		warn("Запустите SquadPort через меню «Пуск».")
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--session" {
		worker(os.Args[2], exe)
		return
	}
	mutex, err := windows.CreateMutex(nil, false, wide(`Local\SquadPort.Window.v1`))
	if err != nil {
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			reopen()
		} else {
			warn("Не удалось открыть окно SquadPort.")
		}
		if mutex != 0 {
			windows.CloseHandle(mutex)
		}
		return
	}
	// Keep the single-instance lock until the worker has finished committing.
	// The original, unelevated process starts the installed client after closing
	// the WebView window and releasing the tray icon.
	var afterClose func() error
	defer func() {
		err := finishWindow(afterClose, func() { windows.CloseHandle(mutex) }, func() error { return restartInstalled(dir) })
		if err != nil {
			warn(err.Error())
		}
	}()
	if v, e := webviewloader.GetInstalledVersion(); e != nil || v == "" {
		pick, _ := windows.MessageBox(0, wide(native("Для интерфейса нужен Microsoft Edge WebView2 Runtime. Открыть страницу загрузки Microsoft?")), wide("SquadPort"), 0x24)
		if pick == 6 {
			windows.ShellExecute(0, wide("open"), wide("https://developer.microsoft.com/microsoft-edge/webview2/"), nil, nil, 1)
		}
		return
	}
	base, err := os.UserCacheDir()
	if err != nil {
		warn("Профиль Windows недоступен.")
		return
	}
	root := filepath.Join(base, "SquadPort")
	if os.MkdirAll(root, 0700) != nil {
		warn("Не удалось создать папку профиля.")
		return
	}
	app, err := openClient(filepath.Join(root, "rooms.dat"), func(b []byte) ([]byte, error) { return crypt(b, true) }, func(b []byte) ([]byte, error) { return crypt(b, false) })
	if err != nil {
		warn("Не удалось загрузить комнаты из профиля Windows. Сохраните резервную копию файла rooms.dat и проверьте доступ к " + root)
		return
	}
	app.os.systemEnglish = systemEnglish
	nativeEnglish.Store(app.english())
	page, err := os.ReadFile(filepath.Join(dir, "ui.html"))
	if err != nil || len(page) > 1<<20 || !strings.Contains(string(page), "__CAPABILITY__") {
		warn("Не удалось прочитать интерфейс. Повторите установку SquadPort.")
		return
	}
	if err = app.initUpdates(dir, update.GitHub); err != nil {
		warn(err.Error())
		return
	}
	user := windows.NewLazySystemDLL("user32.dll")
	metrics := user.NewProc("GetSystemMetrics")
	x, _, _ := metrics.Call(0)
	y, _, _ := metrics.Call(1)
	width, height := uint(1072), uint(744)
	if int(x) > 0 && x <= uintptr(width) {
		width = uint(x) * 96 / 100
	}
	if int(y) > 0 && y < 840 {
		height = uint(y) * 87 / 100
	}
	w := wv.NewWithOptions(wv.WebViewOptions{AutoFocus: true, DataPath: filepath.Join(root, "WebView"), WindowOptions: wv.WindowOptions{Title: "SquadPort", Width: width, Height: height, Center: true, IconId: 1}})
	if w == nil {
		warn("Не удалось запустить WebView2. Переустановите среду Microsoft Edge WebView2 Runtime.")
		return
	}
	defer w.Destroy()
	w.SetSize(706, 515, wv.HintMin)
	hwnd := windows.Handle(uintptr(w.Window()))
	tray := installTray(hwnd)
	defer tray.close()
	app.os = desktop{
		systemEnglish: systemEnglish, languageChanged: func(en bool) {
			nativeEnglish.Store(en)
			w.Dispatch(func() {
				copyText(tray.icon.Tip[:], native("SquadPort · Открыть окно"))
				if tray.active {
					tray.send(1, &tray.icon)
				}
			})
		},
		startup: startupEnabled(exe), tray: tray.active, updated: len(os.Args) == 2 && os.Args[1] == "--updated",
		setStartup: func(on bool) error { return changeStartup(exe, on) },
		open: func(url string) error {
			return windows.ShellExecute(hwnd, wide("open"), wide(url), nil, nil, windows.SW_SHOWNORMAL)
		},
		notify: func(name, change string) { w.Dispatch(func() { tray.balloon(name, change) }) },
	}
	if len(os.Args) == 2 && os.Args[1] == "--tray" {
		tray.hide()
	}
	dark := int32(1)
	windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(uintptr(hwnd), 20, uintptr(unsafe.Pointer(&dark)), 4)
	app.launchers = findLaunchers()
	app.hooks = windowsHooks(dir, hwnd)
	app.run = func(s session, send func(state), cancel <-chan struct{}) {
		app.Lock()
		retry := !app.data.Options.NoRetry
		app.Unlock()
		connectWorker(hwnd, exe, dir, s, send, cancel, retry)
	}
	app.up.launch = func(s update.Source, digest string) error {
		return app.downloadUpdate(s, digest, func(b update.Bundle) {
			w.Dispatch(func() {
				err := app.beginTransfer(hwnd, exe, b, func(complete func() error) {
					w.Dispatch(func() { afterClose = complete; w.Destroy() })
				})
				if err != nil {
					app.transferError(err)
				}
			})
		})
	}
	if app.up.status.Automatic {
		app.Lock()
		_ = app.checkUpdates()
		app.Unlock()
	}
	nonce := gen(24)
	err = w.Bind("squad", func(token string, q request) (view, error) {
		if nonce != token {
			return view{}, fmt.Errorf("no access")
		}
		return app.action(q)
	})
	if err != nil {
		warn("Не удалось открыть интерфейс.")
		return
	}
	w.SetHtml(strings.Replace(string(page), "__CAPABILITY__", nonce, 1))
	w.Run()
	app.Lock()
	app.disconnect()
	app.Unlock()
}

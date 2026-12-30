package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"strings"
	"unicode/utf16"
	"unsafe"
)

const runKey = "Software\\Microsoft\\Windows\\CurrentVersion\\Run"
const trayCallback = 0x8000 + 65
const hideRequest = trayCallback + 1

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	controls      = windows.NewLazySystemDLL("comctl32.dll")
	notifyIcon    = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	postMessage   = user32.NewProc("PostMessageW")
	showWindow    = user32.NewProc("ShowWindow")
	setForeground = user32.NewProc("SetForegroundWindow")
)

func startupCommand(exe string) string { return "\"" + exe + "\" --tray" }
func startupEnabled(exe string) bool {
	k, e := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if e != nil {
		return false
	}
	defer k.Close()
	v, _, e := k.GetStringValue("SquadPort")
	return e == nil && strings.EqualFold(v, startupCommand(exe))
}
func changeStartup(exe string, on bool) error {
	k, _, e := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if e != nil {
		return e
	}
	defer k.Close()
	if on {
		if len(utf16.Encode([]rune(startupCommand(exe)))) >= 260 {
			return errors.New("path too long")
		}
		return k.SetStringValue("SquadPort", startupCommand(exe))
	}
	e = k.DeleteValue("SquadPort")
	if errors.Is(e, registry.ErrNotExist) {
		return nil
	}
	return e
}
func registered(s string) uintptr {
	id, _, _ := user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide(s))))
	return id
}
func reopen() {
	if id := registered("SquadPort.ShowWindow.1"); id != 0 {
		postMessage.Call(0xffff, id, 0, 0)
	}
}

// NOTIFYICONDATAW for Unicode Windows x64, with a shared application icon.
type iconData struct {
	Size               uint32
	Window             uintptr
	ID, Flags, Message uint32
	Icon               uintptr
	Tip                [128]uint16
	State, Mask        uint32
	Info               [256]uint16
	Version            uint32
	Title              [64]uint16
	InfoFlags          uint32
	GUID               windows.GUID
	Balloon            uintptr
}

func copyText(dst []uint16, s string) {
	n := copy(dst[:len(dst)-1], utf16.Encode([]rune(s)))
	if n > 0 && dst[n-1] >= 0xd800 && dst[n-1] <= 0xdbff {
		n--
	}
	dst[n] = 0
}

type systemTray struct {
	h, callback, showID, restartID uintptr
	icon                           iconData
	active, hidden                 bool
}

func (t *systemTray) send(cmd uintptr, d *iconData) bool {
	ok, _, _ := notifyIcon.Call(cmd, uintptr(unsafe.Pointer(d)))
	return ok != 0
}
func (t *systemTray) add() {
	t.active = t.icon.Icon != 0 && t.send(0, &t.icon)
	if !t.active && t.hidden {
		t.restore()
	}
}
func (t *systemTray) remove() {
	if t.active {
		t.send(2, &t.icon)
		t.active = false
	}
}
func (t *systemTray) close() {
	t.remove()
	if t.callback != 0 {
		controls.NewProc("RemoveWindowSubclass").Call(t.h, t.callback, 1)
	}
}
func (t *systemTray) restore() {
	t.hidden = false
	iconic, _, _ := user32.NewProc("IsIconic").Call(t.h)
	if iconic != 0 {
		showWindow.Call(t.h, 9)
	} else {
		showWindow.Call(t.h, 5)
	}
	setForeground.Call(t.h)
}
func (t *systemTray) hide() {
	if t.active {
		t.hidden = true
		showWindow.Call(t.h, 0)
	}
}
func (t *systemTray) balloon(title, text string) {
	foreground, _, _ := user32.NewProc("GetForegroundWindow").Call()
	if !t.active || foreground == t.h && !t.hidden {
		return
	}
	d := t.icon
	d.Flags = 16
	d.InfoFlags = 1
	copyText(d.Title[:], "SquadPort · "+title)
	copyText(d.Info[:], text)
	t.send(1, &d)
}
func (t *systemTray) menu() {
	menu, _, _ := user32.NewProc("CreatePopupMenu").Call()
	if menu == 0 {
		t.restore()
		return
	}
	defer user32.NewProc("DestroyMenu").Call(menu)
	add := user32.NewProc("AppendMenuW")
	add.Call(menu, 0, 1, uintptr(unsafe.Pointer(wide(native("Открыть SquadPort")))))
	add.Call(menu, 0x800, 0, 0)
	add.Call(menu, 0, 2, uintptr(unsafe.Pointer(wide(native("Выйти из SquadPort")))))
	var pt struct{ X, Y int32 }
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	setForeground.Call(t.h)
	id, _, _ := user32.NewProc("TrackPopupMenu").Call(menu, 0x102, uintptr(pt.X), uintptr(pt.Y), 0, t.h, 0)
	postMessage.Call(t.h, 0, 0, 0)
	if id == 1 {
		t.restore()
	} else if id == 2 {
		postMessage.Call(t.h, 0x10, 0, 0)
	}
}
func (t *systemTray) proc(h, msg, wp, lp, sub, ref uintptr) uintptr {
	switch {
	case msg == trayCallback:
		switch lp & 0xffff {
		case 0x202, 0x405, 0x400, 0x401:
			t.restore()
		case 0x205, 0x7b:
			t.menu()
		}
		return 0
	case msg == t.showID && msg != 0:
		t.restore()
		return 0
	case msg == t.restartID && msg != 0:
		t.add()
		return 0
	case msg == 0x112 && wp&0xfff0 == 0xf020 && t.active:
		t.hide()
		return 0
	case msg == 5 && wp == 1 && t.active:
		postMessage.Call(h, hideRequest, 0, 0)
	case msg == hideRequest:
		minimized, _, _ := user32.NewProc("IsIconic").Call(t.h)
		if minimized != 0 {
			t.hide()
		}
		return 0
	case msg == 2:
		t.remove()
	}
	r, _, _ := controls.NewProc("DefSubclassProc").Call(h, msg, wp, lp)
	return r
}
func installTray(hwnd windows.Handle) *systemTray {
	t := &systemTray{h: uintptr(hwnd), showID: registered("SquadPort.ShowWindow.1"), restartID: registered("TaskbarCreated")}
	var module windows.Handle
	_ = windows.GetModuleHandleEx(0, nil, &module)
	i, _, _ := user32.NewProc("LoadIconW").Call(uintptr(module), 1)
	if i == 0 {
		i, _, _ = user32.NewProc("LoadIconW").Call(0, 32512)
	}
	t.icon = iconData{Size: uint32(unsafe.Sizeof(iconData{})), Window: t.h, ID: 1, Flags: 7, Message: trayCallback, Icon: i}
	copyText(t.icon.Tip[:], native("SquadPort · Открыть окно"))
	t.callback = windows.NewCallback(t.proc)
	add := controls.NewProc("SetWindowSubclass")
	if add.Find() != nil {
		t.callback = 0
		return t
	}
	ok, _, _ := add.Call(t.h, t.callback, 1, 0)
	if ok != 0 {
		t.add()
	} else {
		t.callback = 0
	}
	return t
}

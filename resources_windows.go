package main

import (
	"encoding/binary"
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"squadport/internal/payload"
	"strings"
	"syscall"
	"unsafe"
)

var appFiles = map[string][]string{
	"prism":  {"PrismLauncher", "prismlauncher.exe"},
	"poly":   {"PolyMC", "polymc.exe"},
	"multi":  {"MultiMC", "MultiMC.exe"},
	"legacy": {"Legacy Launcher", "LegacyLauncher.exe", "TL.exe", "LegacyLauncherWindows.exe", "TL-Legacy.exe"},
	"tl":     {"TLauncher", "TLauncher.exe"},
}

func localProgram(k, path string) bool {
	if !filepath.IsAbs(path) || len(filepath.VolumeName(path)) != 2 || strings.ContainsAny(path[2:], ":\r\n") || strings.Contains(path, "\"") {
		return false
	}
	for _, name := range appFiles[k][1:] {
		if strings.EqualFold(name, filepath.Base(path)) {
			info, e := os.Stat(path)
			return e == nil && info.Mode().IsRegular()
		}
	}
	return false
}
func findLaunchers() map[string]string {
	found := map[string]string{}
	for k, files := range appFiles {
		for _, dir := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"), os.Getenv("APPDATA"), filepath.Join(os.Getenv("APPDATA"), ".minecraft"), filepath.Join(os.Getenv("USERPROFILE"), "Desktop")} {
			for _, sub := range []string{files[0], ""} {
				for _, n := range files[1:] {
					p := filepath.Join(dir, sub, n)
					if found[k] == "" && localProgram(k, p) {
						found[k] = p
					}
				}
			}
		}
	}
	for k, scheme := range map[string]string{"lunar": "lunarclient", "sjmc": "sjmcl"} {
		if h, e := registry.OpenKey(registry.CLASSES_ROOT, scheme, registry.QUERY_VALUE); e == nil {
			if _, _, e = h.GetStringValue("URL Protocol"); e == nil {
				found[k] = scheme + "://"
			}
			h.Close()
		}
	}
	return found
}
func openItem(hwnd windows.Handle, x card, opt hubPrefs) error {
	spec, e := joinSpec(x, opt)
	if e != nil {
		return e
	}
	var app string
	switch spec.Program {
	case "mstsc":
		root, e := windows.GetSystemDirectory()
		if e != nil {
			return e
		}
		app = filepath.Join(root, "mstsc.exe")
	case "explorer":
		root, e := windows.GetWindowsDirectory()
		if e != nil {
			return e
		}
		app = filepath.Join(root, "explorer.exe")
	case "url":
		return windows.ShellExecute(hwnd, wide("open"), wide(spec.Args[0]), nil, nil, windows.SW_SHOWNORMAL)
	case "launcher":
		if len(appFiles[opt.Launcher]) == 0 || !localProgram(opt.Launcher, opt.Path) {
			return errors.New("unavailable")
		}
		app = opt.Path
	default:
		return errors.New("unavailable")
	}
	cmd := exec.Command(app, spec.Args...)
	cmd.Dir = filepath.Dir(app)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// Only consult local LISTEN rows. Ignore loopback and interfaces outside this room.
var tcpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

func listeners(ip string) (map[int]uint32, error) {
	rows := map[int]uint32{}
	for _, af := range []uint32{windows.AF_INET, windows.AF_INET6} {
		size := uint32(16384)
		for {
			if size > 4<<20 || size < 4 {
				return nil, errors.New("table size")
			}
			buf := make([]byte, size)
			r, _, _ := tcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(af), 3, 0)
			if r == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
				continue
			}
			if r != 0 {
				if af == windows.AF_INET6 {
					break
				}
				return nil, syscall.Errno(r)
			}
			step, host, lenIP, port, pid := 24, 4, 4, 8, 20
			if af == windows.AF_INET6 {
				step, host, lenIP, port, pid = 56, 0, 16, 20, 52
			}
			n := int(binary.LittleEndian.Uint32(buf))
			buf = buf[4:]
			if n > len(buf)/step {
				return nil, errors.New("bad table")
			}
			for i := 0; i < n; i++ {
				row := buf[i*step : (i+1)*step]
				local := net.IP(row[host : host+lenIP])
				if local.IsUnspecified() || local.String() == ip {
					rows[int(binary.BigEndian.Uint16(row[port:]))] = binary.LittleEndian.Uint32(row[pid:])
				}
			}
			break
		}
	}
	return rows, nil
}
func processName(pid uint32) string {
	h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if e != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	name := make([]uint16, 1024)
	size := uint32(len(name))
	if windows.QueryFullProcessImageName(h, 0, &name[0], &size) != nil {
		return ""
	}
	return strings.ToLower(filepath.Base(windows.UTF16ToString(name)))
}

var titleVersion = regexp.MustCompile("(?i)minecraft[^0-9]{0,20}([0-9]+[.][0-9]+(?:[.][0-9]+)?)")
var getTitle = windows.NewLazySystemDLL("user32.dll").NewProc("GetWindowTextW")

type gameWindows struct {
	wanted   map[uint32]bool
	versions map[uint32]string
}

var enumGame = windows.NewCallback(func(hwnd windows.Handle, param unsafe.Pointer) uintptr {
	var pid uint32
	windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	w := (*gameWindows)(param)
	if w.wanted[pid] {
		var buf [512]uint16
		getTitle.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		title := windows.UTF16ToString(buf[:])
		if strings.Contains(strings.ToLower(title), "minecraft") {
			version := ""
			if m := titleVersion.FindStringSubmatch(title); len(m) > 1 {
				version = m[1]
			}
			if _, ok := w.versions[pid]; !ok || version != "" {
				w.versions[pid] = version
			}
		}
	}
	return 1
})

func detectGames(ip string, opt hubPrefs) ([]resource, map[int]bool, error) {
	rows, e := listeners(ip)
	if e != nil {
		return nil, nil, e
	}
	ports := map[int]bool{}
	java := map[uint32]bool{}
	names := map[uint32]string{}
	for port, pid := range rows {
		ports[port] = true
		if !opt.Detect || pid <= 4 {
			continue
		}
		name, ok := names[pid]
		if !ok {
			name = processName(pid)
			names[pid] = name
		}
		if name == "java.exe" || name == "javaw.exe" {
			java[pid] = true
		}
	}
	if !opt.Detect {
		return nil, ports, nil
	}
	win := &gameWindows{java, map[uint32]string{}}
	if len(java) > 0 && !opt.SkipMC {
		windows.EnumWindows(enumGame, unsafe.Pointer(win))
	}
	var out []resource
	for port, pid := range rows {
		kind, title, version := "", "", ""
		switch names[pid] {
		case "terraria.exe", "terrariaserver.exe":
			if !opt.SkipTerraria {
				kind, title = "terraria", "Terraria"
			}
		case "java.exe", "javaw.exe":
			if v, ok := win.versions[pid]; ok {
				kind, title, version = "minecraft", "Minecraft Java", v
			}
		}
		if kind != "" && len(out) < 2 {
			// Avoid publishing unrelated listeners from a game with multiple ports.
			count := 0
			for _, p := range rows {
				if p == pid {
					count++
				}
			}
			if count == 1 {
				out = append(out, resource{Kind: kind, Title: title, Version: version, Port: port})
			}
		}
	}
	return out, ports, nil
}
func statsFor(ip string) ([2]uint64, bool) {
	nic, e := net.InterfaceByName("SquadPort")
	if e != nil || !owns(nic, ip) {
		return [2]uint64{}, false
	}
	row := windows.MibIfRow2{InterfaceIndex: uint32(nic.Index)}
	if windows.GetIfEntry2Ex(1, &row) != nil {
		return [2]uint64{}, true
	}
	return [2]uint64{row.InOctets, row.OutOctets}, true
}
func owns(dev *net.Interface, ip string) bool {
	addrs, _ := dev.Addrs()
	for _, a := range addrs {
		if strings.Split(a.String(), "/")[0] == ip {
			return true
		}
	}
	return false
}
func windowsHooks(dir string, hwnd windows.Handle) appHooks {
	return appHooks{counters: statsFor, detect: detectGames, launch: func(x card, o hubPrefs) error { return openItem(hwnd, x, o) },
		diagnostics: func(ip string) (string, string, bool) {
			adapter, module, conflict := "idle", "ok", false
			if payload.Verify(filepath.Join(dir, "network")) != nil {
				module = "error"
			}
			if ip != "" {
				adapter = "error"
				devs, _ := net.Interfaces()
				for _, d := range devs {
					if owns(&d, ip) {
						if d.Name == "SquadPort" {
							adapter = "ok"
						} else {
							conflict = true
						}
					}
				}
			}
			return adapter, module, conflict
		}}
}

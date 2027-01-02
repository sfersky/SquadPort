package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"squadport/internal/payload"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const pipeRoot = `\\.\pipe\SquadPort.session.`

func bad(msg string) state { return state{Phase: "error", Problem: msg} }
func sameProgram(c net.Conn, exe string, server bool) bool {
	fd, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return false
	}
	var id uint32
	get := windows.GetNamedPipeClientProcessId
	if server {
		get = windows.GetNamedPipeServerProcessId
	}
	if get(windows.Handle(fd.Fd()), &id) != nil {
		return false
	}
	p, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
	if e != nil {
		return false
	}
	defer windows.CloseHandle(p)
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	return windows.QueryFullProcessImageName(p, 0, &buf[0], &n) == nil && strings.EqualFold(windows.UTF16ToString(buf[:n]), exe)
}
func connectWorker(hwnd windows.Handle, exe, dir string, s session, send func(state), cancel <-chan struct{}, retry bool) {
	token := gen(20)
	u, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		send(bad("Нет доступа к профилю Windows."))
		return
	}
	acl := "D:P(A;;GA;;;" + u.User.Sid.String() + ")(A;;GA;;;BA)"
	l, e := winio.ListenPipe(pipeRoot+token, &winio.PipeConfig{SecurityDescriptor: acl})
	if e != nil {
		send(bad("Не удалось создать локальный канал Windows."))
		return
	}
	defer l.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-cancel:
			l.Close()
		case <-done:
		}
	}()
	runtime.LockOSThread()
	init := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	e = windows.ShellExecute(hwnd, wide("runas"), wide(exe), wide("--session "+token), wide(dir), windows.SW_SHOWNORMAL)
	if init == nil {
		windows.CoUninitialize()
	}
	runtime.UnlockOSThread()
	if e != nil {
		send(bad("Windows не разрешила создание сетевого адаптера. Проверьте запрос прав и повторите."))
		return
	}
	tm := time.AfterFunc(22*time.Second, func() { l.Close() })
	c, e := l.Accept()
	tm.Stop()
	if e != nil {
		send(bad("Сетевой модуль не ответил. Повторите подключение."))
		return
	}
	defer c.Close()
	if !sameProgram(c, exe, false) {
		send(bad("Не удалось проверить сетевой модуль."))
		return
	}
	go func() {
		select {
		case <-cancel:
			c.Close()
		case <-done:
		}
	}()
	if json.NewEncoder(c).Encode(networkJob{s, retry}) != nil {
		send(bad("Не удалось передать параметры сети."))
		return
	}
	dec := json.NewDecoder(c)
	for {
		c.SetReadDeadline(time.Now().Add(20 * time.Second))
		var update state
		if dec.Decode(&update) != nil {
			send(bad("Соединение с сетевым модулем прервано."))
			return
		}
		send(update)
		if update.Phase == "error" {
			return
		}
	}
}
func worker(token, exe string) {
	if _, e := hex.DecodeString(token); e != nil || len(token) != 40 || !windows.GetCurrentProcessToken().IsElevated() {
		return
	}
	c, e := winio.DialPipe(pipeRoot+token, nil)
	if e != nil {
		return
	}
	defer c.Close()
	if !sameProgram(c, exe, true) {
		return
	}
	c.SetReadDeadline(time.Now().Add(8 * time.Second))
	var jobInfo networkJob
	if json.NewDecoder(io.LimitReader(c, 2048)).Decode(&jobInfo) != nil || !validSession(jobInfo.Session) {
		return
	}
	s := jobInfo.Session
	c.SetReadDeadline(time.Time{})
	enc := json.NewEncoder(c)
	out := func(v state) error { c.SetWriteDeadline(time.Now().Add(4 * time.Second)); return enc.Encode(v) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { var b [1]byte; c.Read(b[:]); cancel() }()
	root := filepath.Join(filepath.Dir(exe), "network")
	if payload.Verify(root) != nil {
		out(bad("Компоненты EasyTier не прошли проверку. Повторите установку."))
		return
	}
	// A non-inheritable Job handle makes the whole session follow the worker lifetime.
	job, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		out(bad("Windows не создала сеанс."))
		return
	}
	defer windows.CloseHandle(job)
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, e = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); e != nil || windows.AssignProcessToJobObject(job, windows.CurrentProcess()) != nil {
		out(bad("Windows не разрешила запуск отдельного сеанса."))
		return
	}
	env := []string{}
	for _, item := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(item), "ET_") {
			env = append(env, item)
		}
	}
	prepare := func(cmd *exec.Cmd) {
		cmd.Dir = root
		cmd.Env = env
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	}
	attempt := 0
	for ctx.Err() == nil {
		started := time.Now()
		reason := runNetwork(ctx, root, s, out, prepare, attempt)
		if reason == "" || ctx.Err() != nil {
			return
		}
		if time.Since(started) > 2*time.Minute {
			attempt = 0
		}
		if !jobInfo.Retry || attempt >= 5 {
			out(bad(reason))
			return
		}
		attempt++
		for i := 0; i < min(12, 2*attempt); i++ {
			if i%4 == 0 && out(state{Phase: "retry", Attempt: attempt, Problem: reason}) != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}
}
func runNetwork(parent context.Context, root string, s session, out func(state) error, prepare func(*exec.Cmd), attempt int) string {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	listen, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return "Нет свободного локального порта."
	}
	rpc := listen.Addr().String()
	listen.Close()
	nodes := targets(s.Node)
	if attempt%2 == 1 && len(nodes) > 1 {
		nodes[0], nodes[1] = nodes[1], nodes[0]
	}
	core := exec.CommandContext(ctx, filepath.Join(root, "easytier-core.exe"), s.argumentsFor(rpc, nodes)...)
	prepare(core)
	core.Env = append(core.Env, "ET_NETWORK_SECRET="+s.Key[16:])
	if e = core.Start(); e != nil {
		return "Не удалось запустить EasyTier. Повторите установку и проверьте разрешения Windows."
	}
	exited := make(chan struct{})
	go func() { core.Wait(); close(exited) }()
	defer func() { cancel(); <-exited }()
	tick := time.NewTicker(2200 * time.Millisecond)
	defer tick.Stop()
	guard := watchdog{last: time.Now()}
	for {
		select {
		case <-ctx.Done():
			return ""
		case <-exited:
			return "Сетевой процесс остановился. Проверьте наличие адаптера Wintun и закройте другие сеансы."
		case <-tick.C:
			call, finish := context.WithTimeout(ctx, 3500*time.Millisecond)
			cli := exec.CommandContext(call, filepath.Join(root, "easytier-cli.exe"), "-p", rpc, "-o", "json", "peer")
			prepare(cli)
			raw, err := cli.Output()
			finish()
			st, decErr := parsePeers(raw, s.subnet())
			if st.IP != "" && !hasIP(st.IP) {
				st.IP = ""
				st.Phase = "address"
			}
			st, reason := guard.step(time.Now(), st, err == nil && decErr == nil)
			if reason != "" {
				return reason
			}
			st.Attempt = attempt
			if out(st) != nil {
				return ""
			}
		}
	}
}
func hasIP(ip string) bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if strings.Split(a.String(), "/")[0] == ip {
			return true
		}
	}
	return false
}

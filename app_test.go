package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func same(b []byte) ([]byte, error) { return b, nil }
func TestRooms(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	c, e := openClient(path, same, same)
	if e != nil {
		t.Fatal(e)
	}
	act := func(op, x string) view {
		v, e := c.action(request{op, x, ""})
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	v := act("create", "Пермь 01")
	id := v.Selected
	code := act("invite", id).Code
	if !strings.HasPrefix(code, prefix) {
		t.Fatal(code)
	}
	if len(act("join", code).Rooms) != 1 {
		t.Fatal("duplicate")
	}
	for _, bad := range []string{"", "xy", code + "x", code[:7] + "0A" + code[10:], strings.Repeat("X", 600)} {
		if _, e := decodeInvite(bad); e == nil {
			t.Error("accepted bad invite")
		}
	}
	if _, e = c.action(request{"create", "<test>", ""}); e == nil {
		t.Error("unsafe name")
	}
	c2, e := openClient(path, same, same)
	if e != nil || !reflect.DeepEqual(c.data, c2.data) {
		t.Fatal("save/load")
	}
	if len(act("remove", id).Rooms) != 0 {
		t.Fatal("remove")
	}
	if act("join", code).Rooms[0].Name != "Пермь 01" {
		t.Fatal("lost room name")
	}
	for _, n := range []string{"tcp://localhost:23", "127.0.0.1:0", "a.b:99999", "-p:3", "local.org:80 --no-tun", "host.net:999/abc"} {
		if validNode(n) {
			t.Error(n)
		}
	}
}
func TestLocalNetwork(t *testing.T) {
	folder := os.Getenv("ET_TEST_BIN")
	if folder == "" {
		t.Skip("set ET_TEST_BIN to an EasyTier 2.7.2 directory")
	}
	core := filepath.Join(folder, "easytier-core")
	cli := filepath.Join(folder, "easytier-cli")
	local := func() string {
		l, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		defer l.Close()
		return l.Addr().String()
	}
	start := func(key string, args ...string) {
		cmd := exec.Command(core, args...)
		cmd.Env = append(os.Environ(), "ET_NETWORK_SECRET="+key)
		cmd.Dir = t.TempDir()
		cmd.Stderr = os.Stderr
		if e := cmd.Start(); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	}
	relay := local()
	start(gen(16), "--network-name", "lab", "--stun-servers", "--disable-ipv6", "--no-tun", "--disable-upnp", "true", "--listeners", "tcp://"+relay, "-r", local())
	time.Sleep(time.Second)
	r := room{"Проверка", gen(24)}
	inv, e := decodeInvite(invitation(r))
	if e != nil {
		t.Fatal(e)
	}
	clients := []session{{r.Key, "Орион", relay}, {inv.Key, "Nova", relay}}
	a, b := local(), local()
	// A closed port represents a failed primary. Both clients must still meet.
	offline := local()
	for offline == a || offline == b || offline == relay {
		offline = local()
	}
	begin := func(i int, addr string, extra ...string) {
		args := clients[i].argumentsFor(addr, []string{offline, relay})
		for j, w := range args {
			if w == "udp://0.0.0.0:0" {
				args[j] = "udp://127.0.0.1:0"
			}
		}
		args = append(args, "--no-tun", "--stun-servers")
		start(clients[i].Key[16:], append(args, extra...)...)
	}
	read := func(addr string) state {
		out, e := exec.Command(cli, "-p", addr, "-o", "json", "peer").Output()
		if e != nil {
			return state{}
		}
		s, e := parsePeers(out, clients[0].subnet())
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	var x, y state
	begin(1, b)
	for i := 0; i < 30; i++ {
		time.Sleep(time.Second)
		y = read(b)
		if y.IP != "" {
			break
		}
	}
	if y.IP == "" {
		t.Fatal("no virtual address for the echo endpoint")
	}
	rule1, tcpCheck := startEcho(t, y.IP, "tcp")
	rule2, udpCheck := startEcho(t, y.IP, "udp")
	begin(0, a, "--port-forward", rule1, rule2)

	for i := 0; i < 38; i++ {
		time.Sleep(time.Second)
		x = read(a)
		y = read(b)
		if x.IP != "" && y.IP != "" && x.IP != y.IP && len(x.Peers) == 1 && len(y.Peers) == 1 && x.Peers[0].IP == y.IP && y.Peers[0].IP == x.IP && x.Peers[0].Name == "Nova" && y.Peers[0].Name == "Орион" && x.Phase == "ready" && y.Phase == "ready" {
			snapshot, _ := json.Marshal([]state{x, y})
			fmt.Println(string(snapshot))
			t.Run("tcp", tcpCheck)
			t.Run("udp", udpCheck)
			return
		}
	}
	t.Fatalf("no peers: %+v %+v", x, y)
}

func TestNetworkStates(t *testing.T) {
	for _, tc := range []struct {
		json, phase string
		peers       int
	}{
		{"[]", "address", 0},
		{"[{\"cost\":\"Local\",\"ipv4\":\"10.98.3.8\"}]", "waiting", 0},
		{"[{\"cost\":\"Local\",\"ipv4\":\"10.98.3.8\"},{\"cost\":\"p2p\",\"hostname\":\"PublicServer_demo\"}]", "ready", 0},
		{"[{\"cost\":\"Local\",\"ipv4\":\"10.98.3.8\"},{\"cost\":\"p2p\",\"ipv4\":\"10.98.33.1\"}]", "waiting", 0},
		{"[{\"cost\":\"Local\",\"ipv4\":\"10.98.3.8\"},{\"cost\":\"p2p\",\"hostname\":\"Nova\",\"ipv4\":\"10.98.3.1\"}]", "ready", 1},
	} {
		got, err := parsePeers([]byte(tc.json), "10.98.3.")
		if err != nil || got.Phase != tc.phase || len(got.Peers) != tc.peers {
			t.Errorf("%s -> %+v, %v", tc.json, got, err)
		}
	}
}

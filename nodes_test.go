package main

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestOldProfile(t *testing.T) {
	for _, node := range []string{"public.easytier.cn:11010", "public.easytier.top:11010", "room.example.org:11010"} {
		path := filepath.Join(t.TempDir(), "rooms.dat")
		old := prefs{Nick: "Гость", Node: node, Rooms: []room{{"Команда", gen(24)}}}
		raw, _ := json.Marshal(old)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		c, err := openClient(path, same, same)
		if err != nil {
			t.Fatal(err)
		}
		if node != "room.example.org:11010" {
			old.Node = "auto"
		}
		if !reflect.DeepEqual(old, c.data) {
			t.Fatal("did not preserve the profile")
		}
		if saved, err := os.ReadFile(path); err != nil {
			t.Fatal(err)
		} else {
			var d prefs
			if json.Unmarshal(saved, &d) != nil || !reflect.DeepEqual(old, d) {
				t.Fatal("profile not persisted")
			}
		}
		if _, e := c.action(request{Op: "settings", Value: "Гость", Other: "public.easytier.cn:11010"}); e == nil {
			t.Fatal("retired server accepted")
		}
	}
}
func TestNodes(t *testing.T) {
	s := session{Key: gen(24), Nick: "Кот", Node: defaultNode}
	args := s.arguments("127.0.0.1:7591")
	if len(targets(s.Node)) < 2 {
		t.Fatal("no redundancy")
	}
	for _, n := range targets(s.Node) {
		if !validNode(n) || !slices.Contains(args, "tcp://"+n) {
			t.Fatal(n)
		}
	}
	s.Node = normalizeNode(" tcp://Example.org:3215/ ")
	if s.Node != "example.org:3215" || !validChoice(s.Node) {
		t.Fatal("normalization")
	}
	args = s.arguments("127.0.0.1:7591")
	if !slices.Contains(args, "tcp://example.org:3215") {
		t.Fatal("custom node missing")
	}
	for _, n := range targets(defaultNode) {
		if slices.Contains(args, "tcp://"+n) {
			t.Fatal("unwanted third-party connection")
		}
	}
}
func TestCheckTCP(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	addr := l.Addr().String()
	c, err := openClient(filepath.Join(t.TempDir(), "profile"), same, same)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := c.action(request{Op: "check", Value: addr}); e != nil {
		t.Fatal(e)
	}
	until := time.Now().Add(3 * time.Second)
	for {
		v, e := c.action(request{Op: "status"})
		if e != nil || len(v.Checks) != 1 || v.Live.Phase != "off" || v.Node != defaultNode || v.CheckFor != addr {
			t.Fatal("check affected connection or stored node")
		}
		if v.Checks[0].Status == "reachable" {
			break
		}
		if time.Now().After(until) {
			t.Fatal("timeout")
		}
		time.Sleep(10 * time.Millisecond)
	}
	l.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if checkOne(ctx, addr).Status == "reachable" {
		t.Fatal("accepted closed port")
	}
}

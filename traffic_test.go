package main

import (
	"fmt"
	"io"
	"net"

	"testing"
	"time"
)

// In the no-TUN lab, temporarily map two loopback endpoints through instance A
// to the virtual IPv4 of instance B. These are never set up in the GUI client.
func startEcho(t *testing.T, other, proto string) (string, func(*testing.T)) {
	t.Helper()
	local := "127.0.0.1:0"
	var echo, bind string
	if proto == "tcp" {
		srv, err := net.Listen("tcp4", local)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { srv.Close() })
		echo = srv.Addr().String()
		go func() {
			c, err := srv.Accept()
			if err != nil {
				return
			}
			defer c.Close()
			c.SetDeadline(time.Now().Add(8 * time.Second))
			io.Copy(c, c)
		}()
		addr, err := net.Listen("tcp4", local)
		if err != nil {
			t.Fatal(err)
		}
		bind = addr.Addr().String()
		addr.Close()
	} else {
		srv, err := net.ListenPacket("udp4", local)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { srv.Close() })
		echo = srv.LocalAddr().String()
		go func() {
			b := make([]byte, 1500)
			for {
				n, a, e := srv.ReadFrom(b)
				if e != nil {
					return
				}
				srv.WriteTo(b[:n], a)
			}
		}()
		addr, err := net.ListenPacket("udp4", local)
		if err != nil {
			t.Fatal(err)
		}
		bind = addr.LocalAddr().String()
		addr.Close()
	}
	_, p, _ := net.SplitHostPort(echo)
	dest := net.JoinHostPort(other, p)
	return proto + "://" + bind + "/" + dest, func(t *testing.T) {
		conn, err := net.DialTimeout(proto+"4", bind, 3*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(7 * time.Second))
		msg := []byte(gen(300))
		if _, err = conn.Write(msg); err != nil {
			t.Fatal(err)
		}
		r := make([]byte, len(msg))
		if _, err = io.ReadFull(conn, r); err != nil {
			t.Fatalf("%s read: %s", proto, err)
		}
		if string(r) != string(msg) {
			t.Fatal("mismatched payload")
		}
		fmt.Printf("%s echo OK through peer %s (%d bytes)\n", proto, other, len(r))
	}
}

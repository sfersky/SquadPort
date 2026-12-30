package main

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"
)

// Both clients use the same pair. Selecting just the fastest server on each
// machine could put friends on two unrelated servers.
const defaultNode = "auto"

func targets(selection string) []string {
	if selection == defaultNode {
		return []string{"et1.fuis.top:11010", "et.sumnight.top:11010"}
	}
	return []string{selection}
}
func retired(node string) bool {
	switch strings.ToLower(node) {
	case "public.easytier.cn:11010", "public.easytier.top:11010":
		return true
	}
	return false
}
func normalizeNode(in string) string {
	raw := strings.ToLower(strings.TrimSpace(in))
	if raw == "" {
		return defaultNode
	}
	if strings.HasPrefix(raw, "tcp://") {
		raw = strings.TrimSuffix(strings.TrimPrefix(raw, "tcp://"), "/")
	}
	return raw
}
func validChoice(node string) bool { return node == defaultNode || validNode(node) && !retired(node) }

type nodeCheck struct {
	Address, Status string
	Millis          int64
}

// The check only measures a TCP handshake. A successful result does not
// change the session's "ready" state or send an invitation to the server.
func checkOne(ctx context.Context, address string) nodeCheck {
	result := nodeCheck{Address: address}
	start := time.Now()
	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "tcp4", address)
	if err == nil {
		conn.Close()
		result.Status = "reachable"
		result.Millis = max(1, time.Since(start).Milliseconds())
		return result
	}
	var dn *net.DNSError
	var ne net.Error
	switch {
	case errors.As(err, &dn):
		result.Status = "dns"
	case errors.As(err, &ne) && ne.Timeout():
		result.Status = "timeout"
	default:
		result.Status = "failed"
	}
	return result
}

// Called with the client locked. Each check runs outside the WebView thread.
func (c *client) startCheck(choice string) {
	c.checkID++
	id := c.checkID
	nodes := targets(choice)
	c.checkFor = choice
	c.checks = make([]nodeCheck, len(nodes))
	for index, addr := range nodes {
		c.checks[index] = nodeCheck{Address: addr, Status: "checking"}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			r := checkOne(ctx, addr)
			c.Lock()
			defer c.Unlock()
			if c.checkID == id {
				c.checks[index] = r
			}
		}()
	}
}

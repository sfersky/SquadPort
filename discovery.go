package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"slices"
	"time"
)

// Discovery stays on the virtual interface. The channel authenticates room
// membership, not individual users. Sources must also be current EasyTier peers.
const roomPort = 42916

type advertisement struct {
	ID    string
	Stamp int64
	Items []resource
}

func roomCipher(key string) cipher.AEAD {
	sum := sha256.Sum256([]byte("SquadPort.room.v1/" + key))
	block, _ := aes.NewCipher(sum[:])
	a, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		panic(err)
	}
	return a
}
func sealAd(a cipher.AEAD, ip string, m advertisement) []byte {
	b, _ := json.Marshal(m)
	return a.Seal(nil, nil, b, []byte(ip))
}
func readAd(a cipher.AEAD, ip string, buf []byte, now time.Time) (advertisement, bool) {
	var m advertisement
	if len(buf) > 4096 {
		return m, false
	}
	b, e := a.Open(nil, nil, buf, []byte(ip))
	if e != nil || json.Unmarshal(b, &m) != nil || len(m.ID) != 20 || len(m.Items) > 8 || m.Stamp < now.Add(-30*time.Second).UnixMilli() || m.Stamp > now.Add(30*time.Second).UnixMilli() {
		return m, false
	}
	if _, err := hex.DecodeString(m.ID); err != nil {
		return m, false
	}
	seen := map[string]bool{}
	for _, x := range m.Items {
		if !validResource(x) || x.Started < 1 || x.Started > now.Unix()+30 || seen[x.key()] {
			return m, false
		}
		seen[x.key()] = true
	}
	return m, true
}
func (c *client) listenAds(conn *net.UDPConn, a cipher.AEAD, epoch int, ip string) {
	buf := make([]byte, 4097)
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if addr.Port != roomPort {
			continue
		}
		from := addr.IP.String()
		now := time.Now()
		m, ok := readAd(a, from, buf[:n], now)
		if !ok {
			continue
		}
		c.Lock()
		if c.epoch != epoch || c.live.IP != ip || !c.currentPeer(from) || c.live.Phase != "ready" {
			c.Unlock()
			continue
		}
		old := c.hub.remotes[from]
		if old.Stamp >= m.Stamp || now.Sub(old.At) < time.Second {
			c.Unlock()
			continue
		}
		if !c.data.Options.NoNew && modeOf(c.data, c.active) != "work" {
			for _, x := range m.Items {
				if allowed("game", x.Kind) && !slices.ContainsFunc(old.Items, func(t resource) bool { return t.key() == x.key() && t.Started == x.Started }) {
					c.alert("Новая игра · "+x.Title, "New session · "+x.Title)
					break
				}
			}
		}
		c.hub.remotes[from] = remote{m.Items, m.ID, now, m.Stamp}
		c.Unlock()
	}
}
func (c *client) exchange(s session, epoch int, cancel <-chan struct{}) {
	a := roomCipher(s.Key)
	var sock *net.UDPConn
	defer func() {
		if sock != nil {
			sock.Close()
		}
	}()
	pulse := time.NewTicker(2800 * time.Millisecond)
	defer pulse.Stop()
	var bound string
	for {
		select {
		case <-cancel:
			return
		case <-pulse.C:
		}
		c.Lock()
		if epoch != c.epoch {
			c.Unlock()
			return
		}
		ip := c.live.IP
		opts := c.data.Options
		if modeOf(c.data, c.active) == "work" {
			opts.Detect = false
		}
		ready := c.live.Phase == "ready" && !c.live.Stale && !c.live.Conflict && ip != ""
		inspect := opts.Detect || len(c.hub.my) > 0
		c.Unlock()
		if bound != ip || !ready {
			if sock != nil {
				sock.Close()
				sock = nil
			}
			bound = ""
		}
		if !ready {
			continue
		}
		counts, measured := c.hooks.counters(ip)
		if !measured {
			c.Lock()
			if epoch == c.epoch {
				c.hub.Feed = "interface"
			}
			c.Unlock()
			continue
		}
		if sock == nil {
			sock, _ = net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(ip), Port: roomPort})
			if sock != nil {
				bound = ip
				go c.listenAds(sock, a, epoch, ip)
			}
		}
		var found []resource
		var ports map[int]bool
		var err error
		if inspect {
			found, ports, err = c.hooks.detect(ip, opts)
		}
		c.Lock()
		if epoch != c.epoch || ip != c.live.IP || c.live.Phase != "ready" {
			c.Unlock()
			continue
		}
		h := &c.hub
		now := time.Now()
		h.sample(counts, now)
		h.Feed = "ok"
		if sock == nil {
			h.Feed = "blocked"
		} else if err != nil {
			h.Feed = "detect"
		}
		if err == nil && inspect {
			for j := range found {
				found[j].Started = now.Unix()
				for _, old := range h.auto {
					if old.key() == found[j].key() {
						found[j].Started = old.Started
					}
				}
			}
			h.auto = found
			// The port must be listening locally. Never change any sharing settings.
			h.my = slices.DeleteFunc(h.my, func(x resource) bool { return !ports[x.Port] && now.Unix()-x.Started >= 4 })
		} else {
			h.auto = nil
		}
		items := c.localList()
		items = slices.DeleteFunc(items, func(x resource) bool { return !ports[x.Port] })
		msg := advertisement{c.data.DeviceIDs[c.active], now.UnixMilli(), items}
		var dest []string
		for _, p := range c.live.Peers {
			if c.currentPeer(p.IP) {
				dest = append(dest, p.IP)
			}
		}
		c.Unlock()
		if sock != nil && len(dest) > 0 {
			buf := sealAd(a, ip, msg)
			sock.SetWriteDeadline(time.Now().Add(time.Second))
			for _, host := range dest {
				select {
				case <-cancel:
					return
				default:
				}
				sock.WriteToUDP(buf, &net.UDPAddr{IP: net.ParseIP(host), Port: roomPort})
			}
		}
	}
}

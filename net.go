package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strings"
)

func (s session) subnet() string {
	key, _ := hex.DecodeString(s.Key)
	return fmt.Sprintf("10.%d.%d.", 64+int(key[0])%128, key[1])
}
func (s session) arguments(rpc string) []string {
	return s.argumentsFor(rpc, targets(s.Node))
}
func (s session) argumentsFor(rpc string, nodes []string) []string {
	args := []string{
		"--instance-name", "SquadPort", "--network-name", "sp-" + s.Key[:16], "--hostname", s.Nick,
		"--dhcp", s.subnet() + "0/24",
		"--listeners", "udp://0.0.0.0:0", "--rpc-portal", rpc, "--rpc-portal-whitelist", "127.0.0.1/32",
		"--enable-encryption", "true", "--manual-routes", "--relay-network-whitelist",
		"--disable-upnp", "true", "--disable-relay-data", "true", "--disable-kcp-input", "true", "--disable-quic-input", "true",
		"--disable-ipv6", "--multi-thread-count", "2", "--dev-name", "SquadPort", "--console-log-level", "error",
	}
	args = append(args, "--peers")
	for _, node := range nodes {
		args = append(args, "tcp://"+node)
	}
	return args
}

type etPeer struct {
	IP   string `json:"ipv4"`
	Host string `json:"hostname"`
	Cost string `json:"cost"`
	Lat  string `json:"lat_ms"`
	Loss string `json:"loss_rate"`
}

func parsePeers(data []byte, subnet string) (state, error) {
	var entries []etPeer
	if err := json.Unmarshal(data, &entries); err != nil {
		return state{}, err
	}
	v := state{Phase: "address", Peers: []peer{}}
	relay := false
	for _, p := range entries {
		ip := strings.Split(p.IP, "/")[0]
		if strings.EqualFold(p.Cost, "Local") {
			if net.ParseIP(ip) != nil && strings.HasPrefix(ip, subnet) {
				v.IP = ip
			}
			continue
		}
		if net.ParseIP(ip) == nil {
			if strings.HasPrefix(p.Host, "PublicServer") || strings.EqualFold(p.Cost, "p2p") {
				relay = true
			}
			continue
		}
		if !strings.HasPrefix(ip, subnet) {
			continue
		}
		if !validName(p.Host, 32) {
			p.Host = "" // The desktop supplies a localized fallback.
		}
		mode := "Через узел"
		if strings.EqualFold(p.Cost, "p2p") {
			mode = "Напрямую"
		}
		v.Peers = append(v.Peers, peer{ip, p.Host, mode, p.Lat, p.Loss})
	}
	used := map[string]bool{}
	for _, p := range v.Peers {
		if p.IP == v.IP || used[p.IP] {
			v.Conflict = true
		}
		used[p.IP] = true
	}
	if v.IP != "" {
		v.Phase = "waiting"
		if relay || len(v.Peers) > 0 {
			v.Phase = "ready"
		}
	}
	sort.Slice(v.Peers, func(i, j int) bool { return v.Peers[i].Name < v.Peers[j].Name })
	return v, nil
}

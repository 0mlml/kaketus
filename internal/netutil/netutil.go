// Package netutil finds the addresses phones can use to reach this machine.
package netutil

import (
	"net"
	"net/netip"
	"sort"
	"strings"
)

// Candidate is a local address that might be reachable from the LAN.
type Candidate struct {
	Interface string `json:"interface"`
	IP        string `json:"ip"`
}

// virtualPrefixes are interface names that are almost never the LAN.
var virtualPrefixes = []string{"docker", "br-", "veth", "virbr", "vmnet", "vboxnet", "podman", "cni", "flannel", "zt", "tailscale", "tun", "tap", "wg"}

// LANCandidates returns private IPv4 addresses of up, non-loopback
// interfaces, physical-looking interfaces first.
func LANCandidates() []Candidate {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	type ranked struct {
		Candidate
		rank int
	}
	var out []ranked
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			pfx, err := netip.ParsePrefix(a.String())
			if err != nil {
				continue
			}
			ip := pfx.Addr()
			if !ip.Is4() || !ip.IsPrivate() {
				continue
			}
			rank := 0
			for _, p := range virtualPrefixes {
				if strings.HasPrefix(ifc.Name, p) {
					rank = 1
				}
			}
			out = append(out, ranked{Candidate{ifc.Name, ip.String()}, rank})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].rank < out[j].rank })
	res := make([]Candidate, len(out))
	for i, r := range out {
		res[i] = r.Candidate
	}
	return res
}

// IsLoopback reports whether host (an IP, optionally with port) is loopback.
func IsLoopback(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}

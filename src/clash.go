package main

import (
	"encoding/json"
	"strings"
)

// clashConfig is a profile for Clash Meta / Mihomo clients. It carries what these
// clients are known to run: VLESS Vision with REALITY and Hysteria 2. The XHTTP,
// AmneziaWG and Telegram profiles are left out.
func clashConfig(d *Data, x Device) (string, bool) {
	var proxies []m
	var names []string
	if d.Offers(x, "vision") {
		name := x.Name + " VLESS Vision"
		proxies = append(proxies, m{
			"name": name, "type": "vless", "server": d.Domain, "port": portPublic, "uuid": x.UUID,
			"network": "tcp", "tls": true, "udp": true, "flow": "xtls-rprx-vision",
			"servername": d.Domain, "client-fingerprint": d.Fingerprint,
			"reality-opts": m{"public-key": d.RealityPub, "short-id": d.ShortID},
		})
		names = append(names, name)
	}
	if hy2Ready() && d.Offers(x, "hy2") {
		name := x.Name + " Hysteria 2"
		p := m{"name": name, "type": "hysteria2", "server": d.Domain, "port": d.HyPort(),
			"password": x.ID + ":" + x.UUID, "sni": d.Domain}
		if d.HyObfs != "" {
			p["obfs"] = "salamander"
			p["obfs-password"] = d.HyObfs
		}
		if d.HyHop != "" {
			p["ports"] = d.HyHop
		}
		proxies = append(proxies, p)
		names = append(names, name)
	}
	if len(proxies) == 0 {
		return "", false
	}
	// JSON is valid YAML, so every value is quoted and escaped by the encoder.
	one := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	var b strings.Builder
	b.WriteString("# AirGate: профиль для Clash / Mihomo\nmixed-port: 7890\nallow-lan: false\nmode: rule\nlog-level: warning\nproxies:\n")
	for _, p := range proxies {
		b.WriteString("  - " + one(p) + "\n")
	}
	group := m{"name": "AirGate", "type": "select", "proxies": names}
	b.WriteString("proxy-groups:\n  - " + one(group) + "\nrules:\n")
	for _, c := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.0/8", "169.254.0.0/16"} {
		b.WriteString("  - IP-CIDR," + c + ",DIRECT,no-resolve\n")
	}
	b.WriteString("  - MATCH,AirGate\n")
	return b.String(), true
}

// wantsClash: the plain subscription link also works in Clash clients.
func wantsClash(userAgent string) bool {
	ua := strings.ToLower(userAgent)
	for _, k := range []string{"clash", "mihomo", "stash", "verge"} {
		if strings.Contains(ua, k) {
			return true
		}
	}
	return false
}

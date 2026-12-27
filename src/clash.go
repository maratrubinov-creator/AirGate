package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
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
	// DNS: servers are resolved by plain DNS, everything else over DoH, so a spoofed
	// system resolver does not break sites.
	b.WriteString(`dns: {"enable":true,"ipv6":false,"default-nameserver":["1.1.1.1","8.8.8.8"],` +
		`"nameserver":["https://1.1.1.1/dns-query","https://dns.google/dns-query"],` +
		`"proxy-server-nameserver":["1.1.1.1","8.8.8.8"]}` + "\n")
	choice := names
	b.WriteString("proxy-groups:\n")
	if len(names) > 1 {
		auto := m{"name": "Авто", "type": "url-test", "proxies": names, "url": "https://www.gstatic.com/generate_204", "interval": 300, "tolerance": 50}
		b.WriteString("  - " + one(auto) + "\n")
		choice = append([]string{"Авто"}, names...)
	}
	b.WriteString("  - " + one(m{"name": "AirGate", "type": "select", "proxies": choice}) + "\nrules:\n")
	for _, c := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.0/8", "169.254.0.0/16"} {
		b.WriteString("  - IP-CIDR," + c + ",DIRECT,no-resolve\n")
	}
	for _, z := range []string{"ru", "su", "xn--p1ai", "local"} {
		b.WriteString("  - DOMAIN-SUFFIX," + z + ",DIRECT\n")
	}
	b.WriteString("  - GEOIP,RU,DIRECT,no-resolve\n  - MATCH,AirGate\n")
	return b.String(), true
}

// wantsClash: the plain subscription link also works in Clash clients.
func wantsClash(userAgent string) bool {
	ua := strings.ToLower(userAgent)
	for _, k := range []string{"clash", "mihomo", "stash", "verge", "sparkle", "flclash"} {
		if strings.Contains(ua, k) {
			return true
		}
	}
	return false
}

// clashHeaders are the profile headers Clash clients read: the name, the update
// interval and the traffic and expiry of the user.
func clashHeaders(h http.Header, d *Data, x Device, u use) {
	h.Set("Content-Type", "text/yaml; charset=utf-8")
	h.Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(awgLabel(d, x)))
	profileHeaders(h, d, x, u)
}

func profileHeaders(h http.Header, d *Data, x Device, u use) {
	h.Set("Profile-Update-Interval", fmt.Sprint(x.RefreshHours()))
	title := x.SubTitle
	if title == "" {
		title = "AirGate " + x.Name
	}
	h.Set("Profile-Title", "base64:"+base64.StdEncoding.EncodeToString([]byte(title)))
	info := fmt.Sprintf("upload=%d; download=%d", u.MonthUp, u.MonthDown)
	if x.QuotaGB > 0 {
		info += fmt.Sprintf("; total=%d", uint64(x.QuotaGB)*gib)
	}
	if t, err := time.ParseInLocation("2006-01-02", x.Expires, d.zone()); err == nil {
		info += fmt.Sprintf("; expire=%d", t.AddDate(0, 0, 1).Unix())
	}
	h.Set("Subscription-Userinfo", info)
}

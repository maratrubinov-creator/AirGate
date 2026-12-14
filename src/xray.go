package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	portPublic = 443
	siteAddr   = "127.0.0.1:8444"
	// Where REALITY sends the visitors it does not know: the same website, with
	// a PROXY header in front that carries their address.
	realityTarget = "127.0.0.1:8447"
	xhttpAddr     = "127.0.0.1"
	xhttpPort     = 2097
)

type m = map[string]any

func decryption(d *Data) string { return "mlkem768x25519plus.native.600s." + d.EncPriv }
func encryption(d *Data) string { return "mlkem768x25519plus.native.0rtt." + d.EncPub }

func reality(d *Data) m {
	r := m{"target": realityTarget, "xver": 2, "serverNames": []string{d.Domain}, "privateKey": d.RealityPriv, "shortIds": []string{d.ShortID}}
	if d.Tune.VTimeDiff > 0 {
		r["maxTimeDiff"] = d.Tune.VTimeDiff * 1000 // milliseconds
	}
	return r
}

func serverConfig(d *Data) []byte {
	usersOf := func(protocol string) []m {
		users := []m{}
		for _, x := range d.Devices {
			if d.Has(x, protocol) {
				users = append(users, m{"id": x.UUID, "email": x.ID, "flow": "xtls-rprx-vision"})
			}
		}
		return users
	}
	// The front inbound always stays: the website and the panel are behind it.
	// Switching Vision off only removes its users.
	front := m{"users": []m{}, "decryption": "none"}
	if d.On("vision") {
		front["users"] = usersOf("vision")
	}
	if d.On("xhttp") {
		// The PROXY header carries the client address on, so that connected
		// devices can be counted behind the fallback.
		front["fallbacks"] = []m{{"dest": fmt.Sprintf("%s:%d", xhttpAddr, xhttpPort), "xver": 2}}
	}
	plain := []m{} // no Vision flow: TLS ends at nginx
	if d.On("xhttptls") {
		for _, x := range usersOf("xhttptls") {
			delete(x, "flow")
			plain = append(plain, x)
		}
	}
	sniff := m{"enabled": true, "destOverride": []string{"http", "tls", "quic"}, "routeOnly": true}
	frontSniff := sniff
	if d.Tune.VNoSniff {
		frontSniff = m{"enabled": false}
	}
	hidden := xhttpExtra(d.Tune.XPad, d.Tune.XPost)
	hidden["path"], hidden["mode"] = d.XHTTPPath, "auto"
	c := m{
		"log": m{"loglevel": "warning", "access": "none", "error": "/var/log/vpnpanel/xray-error.log"},
		// One public port. Authenticated REALITY connections that carry plain
		// VLESS are the Vision profile; anything else is XHTTP and falls back
		// to the local inbound. Everyone without a key sees the website.
		"inbounds": []m{
			{"tag": "vision", "port": portPublic, "protocol": "vless", "sniffing": frontSniff,
				"settings":       front,
				"streamSettings": m{"network": "raw", "security": "reality", "realitySettings": reality(d)}},
			{"tag": "xhttp", "listen": xhttpAddr, "port": xhttpPort, "protocol": "vless", "sniffing": sniff,
				"settings": m{"users": usersOf("xhttp"), "decryption": decryption(d)},
				"streamSettings": m{"network": "xhttp", "xhttpSettings": hidden,
					"sockopt": m{"acceptProxyProtocol": true}}},
		},
		"outbounds": []m{{"protocol": "freedom", "tag": "direct"}, {"protocol": "blackhole", "tag": "block"}},
		// Per-user counters and user changes, through a local API that the
		// firewall opens to the panel and root only.
		"stats":  m{},
		"api":    m{"tag": "api", "listen": xrayAPI, "services": []string{"StatsService", "HandlerService"}},
		"policy": m{"levels": m{"0": m{"statsUserUplink": true, "statsUserDownlink": true, "statsUserOnline": true}}},
		// VPN clients must not reach services bound to the server itself.
		"routing": m{"domainStrategy": "IPIfNonMatch", "rules": []m{{"ip": []string{"geoip:private"}, "outboundTag": "block"}}},
	}
	if !d.On("xhttp") {
		c["inbounds"] = c["inbounds"].([]m)[:1]
	}
	// It stays while switched off, so that users move in and out without a restart.
	if d.Reserve != "" {
		c["inbounds"] = append(c["inbounds"].([]m), reserveInbound(d, plain, sniff))
	}
	if d.tgOn() {
		in := c["inbounds"].([]m)[0]
		in["listen"], in["port"] = "127.0.0.1", xrayBehindNginx
		// nginx announces the real client address in a PROXY protocol header.
		in["streamSettings"].(m)["rawSettings"] = m{"acceptProxyProtocol": true}
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return b
}

func xrayBin() string {
	if v := os.Getenv("XRAY_BIN"); v != "" {
		return v
	}
	return "/usr/local/bin/xray"
}

// render updates every service config. A file is replaced only when its content
// changes, so a change to one protocol does not restart the others.
func render(dir string, d *Data) error {
	if err := renderXray(dir, d); err != nil {
		return err
	}
	if err := renderAWG(dir, d); err != nil {
		return err
	}
	if err := renderTelegram(dir, d); err != nil {
		return err
	}
	return renderHy2(dir, d)
}

// renderXray validates the config with Xray before replacing the live one. A change
// of users only is handed to the running Xray; anything else asks systemd, which
// watches xray.restart, to restart it.
func renderXray(dir string, d *Data) error {
	live, config := filepath.Join(dir, "xray.json"), serverConfig(d)
	old, oldErr := os.ReadFile(live)
	if oldErr == nil && bytes.Equal(old, config) {
		return nil
	}
	tmp := filepath.Join(dir, "xray.candidate.json")
	if err := os.WriteFile(tmp, config, 0o640); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o640); err != nil {
		return err
	}
	// The test must not open the live error log, so it logs to stderr.
	test := filepath.Join(dir, "xray.test.json")
	var c m
	json.Unmarshal(config, &c)
	c["log"] = m{"loglevel": "warning"}
	b, _ := json.Marshal(c)
	if err := os.WriteFile(test, b, 0o600); err != nil {
		return err
	}
	defer os.Remove(test)
	if out, err := exec.Command(xrayBin(), "run", "-test", "-c", test).CombinedOutput(); err != nil {
		return fmt.Errorf("Xray rejected the config: %s", strings.TrimSpace(string(out)))
	}
	if err := os.Rename(tmp, live); err != nil {
		return err
	}
	if oldErr == nil && switchUsers(dir, old, config) {
		return nil
	}
	return writeAtomic(filepath.Join(dir, "xray.restart"), []byte(randHex(8)+"\n"), 0o640)
}

type link struct{ Title, URL string }

const reserveTitle = "VLESS XHTTP TLS"

func links(d *Data, x Device) []link {
	mk := func(q url.Values, title string) link {
		q.Set("security", "reality")
		q.Set("flow", "xtls-rprx-vision")
		q.Set("sni", d.Domain)
		q.Set("fp", d.Fingerprint)
		q.Set("pbk", d.RealityPub)
		q.Set("sid", d.ShortID)
		u := url.URL{Scheme: "vless", User: url.User(x.UUID), Host: fmt.Sprintf("%s:%d", d.Domain, portPublic),
			RawQuery: strings.ReplaceAll(q.Encode(), "+", "%20"), Fragment: x.Name + " " + title}
		return link{title, u.String()}
	}
	var out []link
	if d.Offers(x, "xhttp") {
		out = append(out, mk(url.Values{"type": {"xhttp"}, "path": {d.XHTTPPath}, "mode": {d.XHTTPMode()},
			"encryption": {encryption(d)}, "extra": {extra(d)}}, "VLESS XHTTP"))
	}
	if d.Reserve != "" && d.Offers(x, "xhttptls") {
		q := url.Values{"security": {"tls"}, "sni": {d.Domain}, "fp": {d.Fingerprint}, "alpn": {d.tlsALPN()},
			"type": {"xhttp"}, "path": {d.reservePath()}, "mode": {d.tlsMode()}, "encryption": {"none"}}
		if d.Tune.TLSPad != "" {
			b, _ := json.Marshal(xhttpExtra(d.Tune.TLSPad, 0))
			q.Set("extra", string(b))
		}
		u := url.URL{Scheme: "vless", User: url.User(x.UUID), Host: fmt.Sprintf("%s:%d", d.Domain, portPublic),
			RawQuery: q.Encode(), Fragment: x.Name + " " + reserveTitle}
		out = append(out, link{reserveTitle, u.String()})
	}
	if d.Offers(x, "vision") {
		out = append(out, mk(url.Values{"type": {"tcp"}, "encryption": {"none"}}, "VLESS Vision"))
	}
	if hy2Ready() && d.Offers(x, "hy2") {
		out = append(out, link{"Hysteria 2", hy2Link(d, x)})
	}
	return out
}

// extra is the JSON of XHTTP settings carried by a link.
func extra(d *Data) string {
	e := xhttpExtra(d.Tune.XPad, d.Tune.XPost)
	e["xmux"] = d.xmux()
	b, _ := json.Marshal(e)
	return string(b)
}

func subscription(d *Data, x Device) string {
	var s []string
	for _, l := range links(d, x) {
		s = append(s, l.URL)
	}
	return base64.StdEncoding.EncodeToString([]byte(strings.Join(s, "\n")))
}

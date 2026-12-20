package main

// Telegram proxies are served by telemt. When they are on, nginx owns TCP 443
// and splits connections by server name: Fake TLS goes to telemt, WEB goes to
// an nginx HTTPS server that forwards it to telemt, everything else goes to Xray.
// All three receive the real client address through the PROXY protocol.

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	xrayBehindNginx = 8446 // Xray moves here from 443 while nginx is in front
	tgTLSPort       = 8445
	tgWebPort       = 18080
)

func (d *Data) tgOn() bool { return d.TgWeb != "" }

// tgSecret is derived from the device key, so removing or disabling a device
// revokes it and nothing new has to be stored.
func tgSecret(x Device) string {
	h := sha256.Sum256([]byte("telegram:" + x.UUID))
	return hex.EncodeToString(h[:16])
}

// SetTelegram turns the proxies on (two extra names and the public IPv4) or off.
func (d *Data) SetTelegram(web, tls, ip string) error {
	if web == "" && tls == "" && ip == "" {
		d.TgWeb, d.TgTLS, d.TgIP = "", "", ""
		return nil
	}
	if !domainRe.MatchString(web) || tls != "" && !domainRe.MatchString(tls) {
		return errors.New("домены нужно писать строчными латинскими буквами")
	}
	if web == tls || web == d.Domain || tls == d.Domain {
		return errors.New("имена панели и прокси должны быть разными")
	}
	if p := net.ParseIP(ip); p == nil || p.To4() == nil {
		return errors.New("нужен внешний IPv4-адрес сервера")
	}
	d.TgWeb, d.TgTLS, d.TgIP = web, tls, ip
	return nil
}

func telemtConfig(d *Data) []byte {
	var users, profiles strings.Builder
	user := func(name, secret string) { fmt.Fprintf(&users, "%q = %q\n", name, secret) }
	profile := func(name string) {
		fmt.Fprintf(&profiles, "\n[[web.vhosts.profiles]]\nuser = %q\nsecret_mode = \"dd\"\n", name)
	}
	n := 0
	for _, x := range d.Devices {
		if d.Has(x, "tg") {
			user(x.ID, tgSecret(x))
			if d.On("tgweb") {
				profile(x.ID)
			}
			n++
		}
	}
	// telemt refuses empty lists, so keep one secret nobody is given. With the
	// web proxy off it is the only web profile, and the site stays up.
	if n == 0 || !d.On("tgweb") {
		h := sha256.Sum256([]byte("telegram-nobody:" + d.EncPriv))
		user("nobody", hex.EncodeToString(h[:16]))
		profile("nobody")
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, `# Создаётся панелью, правки будут перезаписаны.
[general]
use_middle_proxy = false
log_level = "normal"

[general.modes]
classic = false
secure = true
tls = %t

[general.links]
show = []

[network]
ipv4 = true
ipv6 = false

[server]
port = %d
proxy_protocol_trusted_cidrs = ["127.0.0.1/32"]

[server.api]
enabled = false

[server.conntrack_control]
inline_conntrack_control = false

[[server.listeners]]
ip = "127.0.0.1"
port = %d
proxy_protocol = true

[[server.listeners]]
ip = "127.0.0.1"
port = %d
transport = "web"
proxy_protocol = false
web_client_ip_source = "x_forwarded_for"
web_trusted_proxy_cidrs = ["127.0.0.1/32"]

[censorship]
tls_domain = %q
mask = true
mask_host = "127.0.0.1"
mask_port = 8444
tls_emulation = true
tls_front_dir = "tlsfront"
unknown_sni_action = "mask"

[web]
enabled = true
carrier = "https"

[[web.vhosts]]
host = %q
public_addr = "%s:443"

[web.vhosts.decoy]
mode = "static_directory"
directory = %q
index = "index.html"
%s
[access.users]
%s`, d.On("tgtls"), tgTLSPort, tgTLSPort, tgWebPort, cmp.Or(d.TgTLS, d.TgWeb), d.TgWeb, d.TgIP, decoyDir(d.TgWeb), profiles.String(), users.String())
	return b.Bytes()
}

// decoyDir is what an ordinary visitor of the web proxy name sees: its own site
// when there is one, the main site otherwise.
func decoyDir(domain string) string {
	own := filepath.Join(sitesDir, domain)
	if _, err := os.Stat(filepath.Join(own, "index.html")); err == nil {
		return own
	}
	return siteDir
}

// renderTelegram rewrites the file only on a real change; systemd restarts telemt then.
func renderTelegram(dir string, d *Data) error {
	if !d.tgOn() {
		return nil
	}
	path, b := filepath.Join(dir, "telemt.toml"), telemtConfig(d)
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, b) {
		return nil
	}
	return writeAtomic(path, b, 0o640)
}

func tgLinks(d *Data, x Device) []link {
	if !d.tgOn() || !x.Allows("tg") {
		return nil
	}
	secret := tgSecret(x)
	web := url.Values{"server": {d.TgWeb}, "secret": {"dd" + secret}}
	fake := url.Values{"server": {d.TgTLS}, "port": {fmt.Sprint(portPublic)}, "secret": {"ee" + secret + hex.EncodeToString([]byte(d.TgTLS))}}
	var out []link
	if d.On("tgweb") {
		out = append(out, link{"Telegram web proxy", "tg://webproxy?" + web.Encode()})
	}
	if d.On("tgtls") {
		out = append(out, link{"MTProto Fake TLS", "tg://proxy?" + fake.Encode()})
	}
	return out
}

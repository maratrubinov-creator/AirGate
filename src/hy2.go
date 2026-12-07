package main

// Hysteria 2 runs as the official server next to Xray: UDP 443 beside TCP 443.

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
)

var (
	certDir = "/var/lib/vpnpanel-cert"
	siteDir = "/var/www/vpnpanel-site"
)

func hy2Bin() string {
	if v := os.Getenv("HY2_BIN"); v != "" {
		return v
	}
	return "/usr/local/bin/hysteria"
}

// Hysteria 2 needs a real certificate; it stays off until one has been copied.
func hy2Ready() bool {
	for _, f := range []string{"cert.pem", "key.pem"} {
		if _, err := os.Stat(filepath.Join(certDir, f)); err != nil {
			return false
		}
	}
	return true
}

// hy2Config returns JSON, which Hysteria reads as YAML.
func hy2Config(d *Data) []byte {
	users := map[string]string{}
	for _, x := range d.Devices {
		if !x.Disabled && d.On("hy2") {
			users[x.ID] = x.UUID
		}
	}
	if len(users) == 0 {
		// The server refuses an empty list, so keep one password nobody is given.
		users["nobody"] = fmt.Sprintf("%x", sha256.Sum256([]byte("hy2:"+d.EncPriv)))
	}
	acl := []string{}
	for _, n := range []string{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16",
		"100.64.0.0/10", "0.0.0.0/8", "::1/128", "fc00::/7", "fe80::/10"} {
		acl = append(acl, "reject("+n+")")
	}
	b, _ := json.MarshalIndent(m{
		"listen":     fmt.Sprintf(":%d", portPublic),
		"tls":        m{"cert": filepath.Join(certDir, "cert.pem"), "key": filepath.Join(certDir, "key.pem")},
		"auth":       m{"type": "userpass", "userpass": users},
		"masquerade": m{"type": "file", "file": m{"dir": siteDir}},
		"acl":        m{"inline": append(acl, "direct(all)")},
		// Per-user counters for the panel; reachable only from the server itself.
		"trafficStats": m{"listen": hy2API, "secret": hy2APISecret(d)},
	}, "", "  ")
	if !d.On("hy2") {
		// The first line stops systemd from starting the service (ExecCondition).
		return append([]byte("# off\n"), b...)
	}
	return b
}

// renderHy2 rewrites the file only on a real change, so Hysteria is not restarted needlessly.
func renderHy2(dir string, d *Data) error {
	if !hy2Ready() {
		return nil
	}
	path, b := filepath.Join(dir, "hy2.yaml"), hy2Config(d)
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, b) {
		return nil
	}
	return writeAtomic(path, b, 0o640)
}

func hy2Link(d *Data, x Device) string {
	u := url.URL{Scheme: "hysteria2", User: url.UserPassword(x.ID, x.UUID), Host: fmt.Sprintf("%s:%d", d.Domain, portPublic),
		Path: "/", RawQuery: url.Values{"sni": {d.Domain}}.Encode(), Fragment: x.Name + " Hysteria 2"}
	return u.String()
}

func hy2Client(d *Data, dev *Device, port int) []byte {
	b, _ := json.Marshal(m{
		"server": fmt.Sprintf("127.0.0.1:%d", portPublic),
		"auth":   dev.ID + ":" + dev.UUID,
		"tls":    m{"sni": d.Domain},
		"http":   m{"listen": fmt.Sprintf("127.0.0.1:%d", port)},
	})
	return b
}

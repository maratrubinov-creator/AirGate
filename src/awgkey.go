package main

// The text key of AmneziaVPN: "vpn://" and the base64 of a JSON that describes the
// server and holds the usual configuration. The packing is the one of Qt qCompress:
// four bytes of the original length, then zlib. The format follows what other
// tools make for the application; it is checked by importing, not by the code.

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// iniFields reads "Key = value" lines of a configuration, the last one wins.
func iniFields(conf string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(conf, "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return m
}

// awgVPNKey makes the key of one user for the AmneziaVPN application.
func awgVPNKey(d *Data, x Device) string {
	a := d.AWG
	if a == nil {
		return ""
	}
	conf := awgClientConfig(d, x)
	f := iniFields(conf)
	own := map[string]bool{"PrivateKey": true, "Address": true, "DNS": true, "MTU": true, "PublicKey": true, "PresharedKey": true, "AllowedIPs": true, "Endpoint": true, "PersistentKeepalive": true}
	last := map[string]any{
		"config":                strings.NewReplacer("DNS = "+a.DNS, "DNS = $PRIMARY_DNS, $SECONDARY_DNS").Replace(conf),
		"hostName":              d.Domain,
		"port":                  a.Port,
		"client_priv_key":       f["PrivateKey"],
		"client_ip":             strings.TrimSuffix(f["Address"], "/32"),
		"server_pub_key":        f["PublicKey"],
		"psk_key":               f["PresharedKey"],
		"mtu":                   strconv.Itoa(a.MTU),
		"persistent_keep_alive": f["PersistentKeepalive"],
		"allowed_ips":           []string{"0.0.0.0/0", "::/0"},
	}
	awg := map[string]any{
		"isThirdPartyConfig": true,
		"port":               strconv.Itoa(a.Port),
		"transport_proto":    "udp",
		"protocol_version":   map[bool]string{true: "3.1", false: "2"}[a.Version == "3.1"],
	}
	for k, v := range f { // obfuscation parameters keep their own names
		if !own[k] {
			last[k], awg[k] = v, v
		}
	}
	inner, _ := json.Marshal(last)
	awg["last_config"] = string(inner)
	dns := strings.Split(a.DNS, ",")
	for len(dns) < 2 {
		dns = append(dns, dns[0])
	}
	env, _ := json.Marshal(map[string]any{
		"containers":       []any{map[string]any{"container": "amnezia-awg", "awg": awg}},
		"defaultContainer": "amnezia-awg",
		"description":      awgLabel(d, x), // the name the application shows
		"dns1":             strings.TrimSpace(dns[0]),
		"dns2":             strings.TrimSpace(dns[1]),
		"hostName":         d.Domain,
	})
	var z bytes.Buffer
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(len(env)))
	z.Write(n[:])
	w := zlib.NewWriter(&z)
	w.Write(env)
	w.Close()
	return "vpn://" + base64.RawURLEncoding.EncodeToString(z.Bytes())
}

// awgLabel is the connection name: first label of the domain, an underscore
// and the user's name (bkcor_phone), so connections of several servers differ.
func awgLabel(d *Data, x Device) string {
	sub, _, _ := strings.Cut(d.Domain, ".")
	if sub == "" {
		return x.Name
	}
	return sub + "_" + x.Name
}

// awgFileName is the Content-Disposition of the configuration. WireGuard-like
// applications name the connection after the file, so the user's name is used:
// plain ASCII for old clients and the real name in filename*.
func awgFileName(d *Data, x Device) string {
	var ascii, full strings.Builder
	for _, r := range awgLabel(d, x) {
		switch {
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_':
			ascii.WriteRune(r)
			full.WriteRune(r)
		case r == ' ' || r == '.':
			ascii.WriteByte('_')
			full.WriteByte('_')
		case r > 127 && unicode.IsLetter(r):
			full.WriteRune(r)
		}
	}
	squeeze := func(v string) string {
		for strings.Contains(v, "__") {
			v = strings.ReplaceAll(v, "__", "_")
		}
		return strings.Trim(v, "_")
	}
	a, f := squeeze(ascii.String()), squeeze(full.String())
	if a == "" {
		a = "awg-" + x.ID
	}
	if f == "" {
		f = a
	}
	return `attachment; filename="` + a + `.conf"; filename*=UTF-8''` + url.PathEscape(f+".conf")
}

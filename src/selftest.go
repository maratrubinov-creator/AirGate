package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// selftest starts a temporary Xray client and loads a page through each profile.
func selftest(d *Data) error {
	enabled := slices.ContainsFunc(d.Devices, func(x Device) bool { return !x.Disabled })
	if !enabled {
		return fmt.Errorf("нет включённых пользователей")
	}
	failed, tried := 0, 0
	for _, p := range []struct{ id, name string }{{"xhttp", "VLESS XHTTP"}, {"xhttptls", reserveTitle}, {"vision", "VLESS Vision"}, {"hy2", "Hysteria 2"}} {
		if !d.On(p.id) || p.id == "hy2" && !hy2Ready() || p.id == "xhttptls" && d.Reserve == "" {
			continue
		}
		// Each profile is checked with a user who is allowed to use it.
		i := slices.IndexFunc(d.Devices, func(x Device) bool { return d.Has(x, p.id) })
		if i < 0 {
			fmt.Printf(say("  профиль %s: не проверен, ни у кого не включён\n", "  profile %s: not checked, no user has it on\n"), p.name)
			continue
		}
		tried++
		if err := try(d, &d.Devices[i], p.name); err != nil {
			fmt.Printf(say("  профиль %s: НЕ РАБОТАЕТ: %v\n", "  profile %s: DOES NOT WORK: %v\n"), p.name, err)
			failed++
		} else {
			fmt.Printf(say("  профиль %s: работает\n", "  profile %s: works\n"), p.name)
		}
	}
	if tried == 0 {
		fmt.Println(say("  включённых профилей нет, проверять нечего", "  no profiles are on, nothing to check"))
		return nil
	}
	if failed > 0 {
		return fmt.Errorf("не прошло профилей: %d", failed)
	}
	return nil
}

func try(d *Data, dev *Device, profile string) error {
	uuid := dev.UUID
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	enc := "none"
	stream := m{"network": "raw", "security": "reality", "realitySettings": m{
		"serverName": d.Domain, "fingerprint": d.Fingerprint, "password": d.RealityPub, "shortId": d.ShortID}}
	if profile == "VLESS XHTTP" {
		enc = encryption(d)
		stream["network"] = "xhttp"
		e := xhttpExtra(d.Tune.XPad, d.Tune.XPost)
		e["xmux"] = d.xmux()
		stream["xhttpSettings"] = m{"path": d.XHTTPPath, "mode": d.XHTTPMode(), "extra": e}
	}
	flow := "xtls-rprx-vision"
	if profile == reserveTitle {
		flow = ""
		stream = m{"network": "xhttp", "security": "tls", "xhttpSettings": m{"path": d.reservePath(), "mode": d.tlsMode(), "extra": xhttpExtra(d.Tune.TLSPad, 0)},
			"tlsSettings": m{"serverName": d.Domain, "fingerprint": d.Fingerprint, "alpn": strings.Split(d.tlsALPN(), ",")}}
	}
	out := m{"protocol": "vless", "streamSettings": stream, "settings": m{
		"address": "127.0.0.1", "port": portPublic, "id": uuid, "encryption": enc, "flow": flow}}
	c := m{
		"log":       m{"loglevel": "warning"},
		"inbounds":  []m{{"listen": "127.0.0.1", "port": port, "protocol": "http"}},
		"outbounds": []m{out},
	}
	dir, err := os.MkdirTemp("", "selftest")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	b, _ := json.Marshal(c)
	f := filepath.Join(dir, "client.json")
	bin, args := xrayBin(), []string{"run", "-c", f}
	if profile == "Hysteria 2" {
		b, f = hy2Client(d, dev, port), filepath.Join(dir, "client.yaml")
		bin, args = hy2Bin(), []string{"client", "-c", f}
	}
	if err := os.WriteFile(f, b, 0o600); err != nil {
		return err
	}
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "HYSTERIA_DISABLE_UPDATE_CHECK=1")
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	time.Sleep(time.Second)
	proxy, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	hc := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}
	r, err := hc.Get("https://www.gstatic.com/generate_204")
	if err != nil {
		return err
	}
	r.Body.Close()
	if r.StatusCode != 204 {
		return fmt.Errorf("HTTP %d", r.StatusCode)
	}
	return nil
}

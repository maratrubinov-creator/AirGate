package main

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestUserProtocols(t *testing.T) {
	certDir = t.TempDir()
	os.WriteFile(certDir+"/cert.pem", nil, 0o600)
	os.WriteFile(certDir+"/key.pem", nil, 0o600)
	d := NewData("example.org", "pw")
	d.Devices = []Device{{ID: "aa", Name: "a", UUID: "uuid-a", Token: "01"}, {ID: "bb", Name: "b", UUID: "uuid-b", Token: "02"}}
	if err := d.SetTelegram("w.example.org", "t.example.org", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	a := func() Device { return d.Devices[0] }
	// Front, XHTTP and reserve inbound each list the user once.
	if n := strings.Count(string(serverConfig(d)), "uuid-a"); n != 3 {
		t.Fatal("all VLESS profiles", n)
	}
	d.SetUserProtocol("aa", "vision", false)
	c := string(serverConfig(d))
	if strings.Count(c, "uuid-a") != 2 || strings.Count(c, "uuid-b") != 3 || len(links(d, a())) != 3 {
		t.Fatal("vision off for one user", links(d, a()))
	}
	for _, p := range []string{"xhttp", "xhttptls", "hy2", "tg"} {
		d.SetUserProtocol("aa", p, false)
	}
	if len(links(d, a())) != 0 || len(tgLinks(d, a())) != 0 || len(tgLinks(d, d.Devices[1])) != 1 {
		t.Fatal("links of a user without protocols")
	}
	for name, cfg := range map[string]string{"xray": string(serverConfig(d)), "hy2": string(hy2Config(d)), "telemt": string(telemtConfig(d))} {
		if strings.Contains(cfg, "uuid-a") || strings.Contains(cfg, tgSecret(a())) {
			t.Fatal("still accepted by", name)
		}
	}
	d.AWG = newAWG(40000, "2.0")
	d.numberDevices()
	key := wgPublic(d.AWG.deviceKey(a()))
	if !strings.Contains(string(awgServerConfig(d)), key) {
		t.Fatal("awg peer")
	}
	d.SetUserProtocol("aa", "awg", false)
	if strings.Contains(string(awgServerConfig(d)), key) {
		t.Fatal("awg peer must be removed")
	}
	d.SetUserProtocol("aa", "awg", true)
	if !a().Allows("awg") || a().Allows("xhttp") {
		t.Fatal("switch back")
	}
}

func TestOnline(t *testing.T) {
	d := NewData("example.org", "pw")
	d.Devices = []Device{{ID: "aa", UUID: "uuid-a"}, {ID: "bb", UUID: "uuid-b"}}
	d.AWG = newAWG(40000, "2.0")
	d.numberDevices()
	got := map[string]online{}
	if err := parseXrayOnline([]byte(`{"users":[{"email":"aa","ips":[{"ip":"192.0.2.5","lastSeen":1},{"ip":"192.0.2.6","lastSeen":2}]}]}`), got); err != nil {
		t.Fatal(err)
	}
	if err := parseHy2Online([]byte(`{"aa":1}`), got); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	k0, k1 := wgPublic(d.AWG.deviceKey(d.Devices[0])), wgPublic(d.AWG.deviceKey(d.Devices[1]))
	var seen awgSeen
	seen.sample(map[string][2]uint64{k0: {100, 0}, k1: {500, 0}}, now)
	seen.online(d, now, got)
	if got["aa"].AWG != 0 {
		t.Fatal("old bytes are not a connection")
	}
	seen.sample(map[string][2]uint64{k0: {132, 0}, k1: {500, 900}}, now.Add(awgSample))
	seen.online(d, now.Add(2*awgSample), got)
	if got["aa"] != (online{VLESS: 2, Hy2: 1, AWG: 1}) || got["bb"].Total() != 0 || connectedText(got["aa"]) != "VLESS 2 · Hysteria 1 · AmneziaWG 1" {
		t.Fatal(got)
	}
	gone := map[string]online{}
	seen.online(d, now.Add(awgSample+awgFresh), gone)
	if len(gone) != 0 {
		t.Fatal("a silent peer must drop out")
	}
	if err := parseXrayOnline([]byte(`{}`), got); err != nil {
		t.Fatal(err)
	}
}

func TestClients(t *testing.T) {
	dir := t.TempDir()
	g := newRegistry(dir)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	head := func(kv ...string) http.Header {
		h := http.Header{}
		for i := 0; i < len(kv); i += 2 {
			h.Set(kv[i], kv[i+1])
		}
		return h
	}
	g.seen("aa", head("User-Agent", "Mozilla/5.0"), now)
	g.seen("aa", head("User-Agent", "v2rayNG/1.9.0"), now)
	g.seen("aa", head("User-Agent", "v2rayNG/1.9.1"), now.Add(time.Hour))
	g.seen("aa", head("User-Agent", "Happ/3.0/ios", "X-Hwid", "SECRET-HWID", "X-Device-Model", "iPhone 15", "X-Device-Os", "iOS"), now.Add(2*time.Hour))
	l := newRegistry(dir).of("aa")
	if len(l) != 2 || l[0].Model != "iPhone 15" || !l[0].HWID || l[1].App != "v2rayNG 1.9.1" || !l[1].First.Equal(now) {
		t.Fatal(l)
	}
	if b, _ := os.ReadFile(dir + "/clients.json"); strings.Contains(string(b), "SECRET-HWID") {
		t.Fatal("hardware ID must be stored hashed")
	}
	for i := range maxClients + 5 {
		g.seen("aa", head("User-Agent", "x", "X-Hwid", strings.Repeat("h", i+1)), now.Add(time.Duration(i)*time.Minute+3*time.Hour))
	}
	if len(g.of("aa")) != maxClients {
		t.Fatal("limit")
	}
	g.forget("aa", g.of("aa")[0].Key)
	if len(g.of("aa")) != maxClients-1 {
		t.Fatal("forget one")
	}
	g.forget("aa", "")
	if len(g.of("aa")) != 0 {
		t.Fatal("forget all")
	}
}

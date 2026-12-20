package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestTelegram(t *testing.T) {
	mtproto = true
	defer func() { mtproto = false }()
	dir := t.TempDir()
	os.WriteFile(dir+"/xray", []byte("#!/bin/sh\nexit 0\n"), 0o755)
	t.Setenv("XRAY_BIN", dir+"/xray")
	d := NewData("vpn.example.org", "pw")
	a := Device{ID: "aa", Name: "a", UUID: newUUID(), Token: "ab"}
	b := Device{ID: "bb", Name: "b", UUID: newUUID(), Token: "cd", Disabled: true}
	d.Devices = []Device{a, b}
	if len(tgLinks(d, a)) != 0 {
		t.Fatal("off by default")
	}
	for _, bad := range [][3]string{{"vpn.example.org", "t.example.org", "192.0.2.1"}, {"t.example.org", "t.example.org", "192.0.2.1"},
		{"w.example.org", "t.example.org", "::1"}, {"w.example.org\"", "t.example.org", "192.0.2.1"}} {
		if d.SetTelegram(bad[0], bad[1], bad[2]) == nil {
			t.Fatal("accepted", bad)
		}
	}
	if err := d.SetTelegram("w.example.org", "t.example.org", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if err := render(dir, d); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(dir + "/telemt.toml")
	c := string(cfg)
	if !strings.Contains(c, tgSecret(a)) || strings.Contains(c, tgSecret(b)) || strings.Contains(c, `"bb"`) {
		t.Fatal("only enabled devices may use the proxy")
	}
	t.Log(c)
	if !strings.Contains(c, "proxy_protocol = true") || !strings.Contains(string(serverConfig(d)), "rawSettings") {
		t.Fatal("nginx sends the client address, both sides must expect it")
	}
	var x struct {
		Inbounds []struct {
			Listen string
			Port   int
		}
	}
	raw, _ := os.ReadFile(dir + "/xray.json")
	json.Unmarshal(raw, &x)
	for _, in := range x.Inbounds {
		if in.Listen != "127.0.0.1" {
			t.Fatal("nginx owns 443, Xray must be local")
		}
	}
	l := tgLinks(d, a)
	if l[0].URL != "tg://webproxy?secret=dd"+tgSecret(a)+"&server=w.example.org" ||
		!strings.Contains(l[1].URL, "secret=ee"+tgSecret(a)+"742e6578616d706c652e6f7267") {
		t.Fatal(l)
	}
	d.Devices[0].Disabled = true
	if c := string(telemtConfig(d)); !strings.Contains(c, `"nobody"`) || strings.Contains(c, tgSecret(a)) {
		t.Fatal("no users")
	}
	d.SetTelegram("", "", "")
	if strings.Contains(string(serverConfig(d)), "8446") || strings.Contains(string(serverConfig(d)), "rawSettings") || d.Validate() != nil {
		t.Fatal("off")
	}
}

func TestTelegramSwitches(t *testing.T) {
	mtproto = true
	defer func() { mtproto = false }()
	d := NewData("vpn.example.org", "pw")
	a := Device{ID: "aa", Name: "a", UUID: newUUID(), Token: "ab"}
	d.Devices = []Device{a}
	if err := d.SetTelegram("web.example.org", "tls.example.org", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	d.SetProtocol("tgweb", false)
	c := string(telemtConfig(d))
	if strings.Contains(c, `user = "aa"`) || !strings.Contains(c, `user = "nobody"`) || !strings.Contains(c, "tls = true") {
		t.Fatal("web off", c)
	}
	if l := tgLinks(d, a); len(l) != 1 || l[0].Title != "MTProto Fake TLS" {
		t.Fatal("links", l)
	}
	d.SetProtocol("tgweb", true)
	d.SetProtocol("tgtls", false)
	c = string(telemtConfig(d))
	if !strings.Contains(c, `user = "aa"`) || strings.Contains(c, "nobody") || !strings.Contains(c, "tls = false") {
		t.Fatal("fake tls off", c)
	}
	if l := tgLinks(d, a); len(l) != 1 || l[0].Title != "Telegram web proxy" {
		t.Fatal("links", l)
	}
}

// Fake TLS is shelved: no link, off in telemt, and one name is enough.
func TestWebOnly(t *testing.T) {
	d := NewData("vpn.example.org", "pw")
	a := Device{ID: "aa", Name: "a", UUID: newUUID(), Token: "ab"}
	d.Devices = []Device{a}
	if err := d.SetTelegram("web.example.org", "", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	c := string(telemtConfig(d))
	if !strings.Contains(c, "tls = false") || !strings.Contains(c, `tls_domain = "web.example.org"`) {
		t.Fatal(c)
	}
	if l := tgLinks(d, a); len(l) != 1 || l[0].Title != "Telegram web proxy" || d.Validate() != nil {
		t.Fatal(l)
	}
}

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClashProfile(t *testing.T) {
	d := NewData("vpn.example.com", "pw")
	x := Device{ID: "a1", Name: `Анна "тест"`, UUID: "00000000-0000-4000-8000-000000000001"}
	out, ok := clashConfig(d, x)
	if !ok || !strings.Contains(out, `"type":"vless"`) || !strings.Contains(out, `"reality-opts"`) ||
		!strings.Contains(out, `"flow":"xtls-rprx-vision"`) || !strings.Contains(out, "MATCH,AirGate") {
		t.Fatalf("profile is incomplete:\n%.300s", out)
	}
	if !strings.Contains(out, `Анна \"тест\"`) {
		t.Fatalf("name is not escaped:\n%.300s", out)
	}
	if strings.Contains(out, "xhttp") || strings.Contains(out, "vless://") {
		t.Fatal("unsupported profiles must stay out")
	}
	for _, ua := range []string{"clash.meta/1.19", "ClashVerge/2.0", "mihomo", "Stash/2.5"} {
		if !wantsClash(ua) {
			t.Fatalf("%s is a Clash client", ua)
		}
	}
	if wantsClash("Hiddify/2.0") || wantsClash("v2rayN/7") {
		t.Fatal("other clients get the plain subscription")
	}
}

func TestClashFull(t *testing.T) {
	dir := t.TempDir()
	old := certDir
	certDir = dir
	defer func() { certDir = old }()
	for _, f := range []string{"cert.pem", "key.pem"} {
		os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o600)
	}
	d := NewData("vpn.example.com", "pw")
	d.HyObfs, d.HyHop = "obfs", "20000-30000"
	x := Device{ID: "a1", Name: "Анна", UUID: "00000000-0000-4000-8000-000000000001", Expires: "2027-01-31", QuotaGB: 10}
	out, ok := clashConfig(d, x)
	for _, want := range []string{`"type":"hysteria2"`, `"ports":"20000-30000"`, `"obfs":"salamander"`, `"type":"url-test"`,
		"dns:", "GEOIP,RU,DIRECT,no-resolve", "DOMAIN-SUFFIX,ru,DIRECT", `"proxies":["Авто"`} {
		if !ok || !strings.Contains(out, want) {
			t.Fatalf("no %s in the profile", want)
		}
	}
	h := http.Header{}
	clashHeaders(h, d, x, use{MonthUp: 5, MonthDown: 7})
	got := h.Get("Subscription-Userinfo")
	if !strings.HasPrefix(got, "upload=5; download=7; total=10737418240; expire=") || h.Get("Profile-Update-Interval") != "12" ||
		!strings.Contains(h.Get("Content-Disposition"), "UTF-8''") {
		t.Fatalf("headers: %v", h)
	}
	if !wantsClash("FlClash/0.8") || !wantsClash("sparkle/1.6") {
		t.Fatal("more clients")
	}
}

package main

import (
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

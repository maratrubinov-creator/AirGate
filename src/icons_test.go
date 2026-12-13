package main

import (
	"strings"
	"testing"
)

func TestIcons(t *testing.T) {
	for name, want := range map[string]string{
		"xhttp": "xhttp", "vision": "vision", "xhttptls": "tls", "hy2": "hy", "awg": "awg", "tg": "tg", "tgweb": "tg", "tgtls": "tg",
		"VLESS + XHTTP + REALITY": "xhttp", "VLESS + Vision + REALITY": "vision", "VLESS + XHTTP + TLS": "tls",
		"Hysteria 2": "hy", "AmneziaWG 2.0": "awg", "Telegram web proxy": "tg", "Прокси Telegram": "tg", "telemt": "tg",
		"Xray": "xray", "Caddy": "caddy", "nginx": "nginx", "Веб-сервер": "caddy", "Панель": "panel", "Ядро": "",
	} {
		if got := iconKind(name); got != want {
			t.Errorf("%q: %q instead of %q", name, got, want)
		}
		// Every sign that is named has a drawing and a colour.
		if want != "" && !strings.Contains(pageHTML, `<symbol id="pi-`+want+`"`) {
			t.Error("no drawing for", want)
		}
	}
}

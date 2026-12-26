package main

import (
	"html/template"
	"strings"
)

// Small signs in front of the names of protocols and engines. They are the
// panel's own drawings, one for each kind, not the logos of the projects.

// iconKind picks the sign by an identifier or by the name shown.
func iconKind(name string) string {
	n := strings.ToLower(name)
	// The order matters: "tgtls" is Telegram, "VLESS + XHTTP + TLS" is TLS.
	for _, k := range []struct{ part, kind string }{
		{"tg", "tg"}, {"telegram", "tg"}, {"telemt", "tg"},
		{"tls", "tls"}, {"certbot", "tls"}, {"vision", "vision"}, {"xhttp", "xhttp"},
		{"hy2", "hy"}, {"hysteria", "hy"}, {"awg", "awg"}, {"amnezia", "awg"},
		{"xray", "xray"}, {"nginx", "nginx"},
		{"веб", "nginx"}, {"панель", "panel"},
	} {
		if strings.Contains(n, k.part) {
			return k.kind
		}
	}
	return ""
}

// icon is the sign itself; the drawings are in the sprite of the page.
func icon(name string) template.HTML {
	k := iconKind(name)
	if k == "" {
		return ""
	}
	return template.HTML(`<svg class="pi k-` + k + `" viewBox="0 0 24 24" aria-hidden="true"><use href="#pi-` + k + `"/></svg>`)
}

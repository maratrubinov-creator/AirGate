package main

// The web server in front of the site and the panel: Caddy, or Nginx.

import (
	"errors"
	"os"
	"strings"
)

// Written by webserver.sh, which runs as root.
var webMark = "/etc/vpnpanel.web"

func webServer() string {
	if b, _ := os.ReadFile(webMark); strings.TrimSpace(string(b)) == "nginx" {
		return "nginx"
	}
	return "caddy"
}

func switchWebServer(p *post) error {
	to := p.field("to")
	switch {
	case !p.confirmed() || to == webServer():
		return nil
	case to != "nginx" && to != "caddy":
		return errors.New("неизвестный веб-сервер")
	}
	return p.s.install("webserver", to)
}

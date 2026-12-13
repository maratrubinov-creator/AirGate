package main

import (
	"net/netip"
	"regexp"
	"strings"
)

var (
	ipv4Like = regexp.MustCompile(`(?:\d{1,3}\.){3}\d{1,3}`)
	ipv6Like = regexp.MustCompile(`[0-9A-Fa-f]*:[0-9A-Fa-f]*:[0-9A-Fa-f:.]*`)
)

// hideIPs keeps client addresses off the page: a screenshot of the log is often
// sent on. Addresses of this machine itself stay, they help to read the log.
func hideIPs(s string) string {
	hide := func(text string) string {
		a, err := netip.ParseAddr(text)
		if err != nil || a.IsLoopback() || a.IsUnspecified() {
			return text
		}
		return "<IP>"
	}
	s = ipv6Like.ReplaceAllStringFunc(s, func(found string) string {
		// Glued to "tcp:" before it or to a full stop after it.
		body := strings.TrimRight(found, ".")
		tail := found[len(body):]
		if _, err := netip.ParseAddr(body); err != nil && strings.HasSuffix(body, ":") {
			body, tail = body[:len(body)-1], ":"+tail
		}
		head := ""
		if _, err := netip.ParseAddr(body); err != nil && strings.HasPrefix(body, ":") {
			head, body = ":", body[1:]
		}
		return head + hide(body) + tail
	})
	return ipv4Like.ReplaceAllStringFunc(s, hide)
}

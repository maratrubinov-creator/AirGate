package main

// The reserve profile is XHTTP over ordinary TLS, in case REALITY stops getting
// through. Such a visitor holds no REALITY key, so Xray passes the connection to
// Caddy like any other browser, and Caddy hands one secret path back to Xray.

const (
	reservePort = 2098
	// Caddy sees every visitor as Xray on this server, and Xray does not count
	// 127.0.0.1 as being online. This documentation address stands in, so that
	// switching a user off still ends the connections made this way.
	reserveClient = "192.0.2.1"
	reserveHeader = "X-Reserve" // set by Caddy, it makes Xray trust the address
)

// fillReserve gives the profile its secret path, once.
func (d *Data) fillReserve() {
	if d.Reserve == "" {
		d.Reserve = randHex(12)
	}
}

// reservePath is what apps ask for. Caddy knows only the first part, which stays,
// so new keys need no root: Xray alone refuses the old second part. It is empty
// until the keys are first changed, so links made earlier keep working.
func (d *Data) reservePath() string {
	if d.ReserveTail == "" {
		return "/" + d.Reserve
	}
	return "/" + d.Reserve + "/" + d.ReserveTail
}

func reserveInbound(d *Data, users []m, sniff m) m {
	path := xhttpExtra(d.Tune.TLSPad, 0)
	path["path"], path["mode"] = d.reservePath(), "auto"
	return m{"tag": "xhttptls", "listen": xhttpAddr, "port": reservePort, "protocol": "vless", "sniffing": sniff,
		"settings": m{"users": users, "decryption": "none"},
		"streamSettings": m{"network": "xhttp", "xhttpSettings": path,
			"sockopt": m{"trustedXForwardedFor": []string{reserveHeader}}}}
}

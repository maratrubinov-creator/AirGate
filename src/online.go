package main

// Who is connected right now. Xray reports client addresses per user, Hysteria a
// number of clients, AmneziaWG the time of the last handshake. Only counts are
// kept: addresses are never stored or shown.

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// A WireGuard peer renews its handshake every two minutes while it is in use.
const awgFresh = 3 * time.Minute

type online struct{ VLESS, Hy2, AWG int }

func (o online) Total() int { return o.VLESS + o.Hy2 + o.AWG }

// parseXrayOnline reads "xray api statsonlineiplist -all".
func parseXrayOnline(b []byte, into map[string]online) error {
	var out struct {
		Users []struct {
			Email string            `json:"email"`
			Ips   []json.RawMessage `json:"ips"`
		} `json:"users"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	for _, u := range out.Users {
		o := into[u.Email]
		o.VLESS = len(u.Ips)
		into[u.Email] = o
	}
	return nil
}

// parseHy2Online reads GET /online of Hysteria: connected clients per user.
func parseHy2Online(b []byte, into map[string]online) error {
	var out map[string]int
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	for id, n := range out {
		o := into[id]
		o.Hy2 = n
		into[id] = o
	}
	return nil
}

// awgOnline reads "awg show latest-handshakes": public key and Unix time.
func awgOnline(d *Data, b []byte, now time.Time, into map[string]online) {
	if d.AWG == nil {
		return
	}
	fresh := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) == 2 {
			if t, err := strconv.ParseInt(f[1], 10, 64); err == nil && t > 0 && now.Sub(time.Unix(t, 0)) < awgFresh {
				fresh[f[0]] = true
			}
		}
	}
	for _, x := range d.Devices {
		if d.Has(x, "awg") && fresh[wgPublic(d.AWG.deviceKey(x))] {
			o := into[x.ID]
			o.AWG = 1
			into[x.ID] = o
		}
	}
}

func collectOnline(d *Data, now time.Time) map[string]online {
	out := map[string]online{}
	if b, err := exec.Command(xrayBin(), "api", "statsonlineiplist", "--server="+xrayAPI, "-all").Output(); err == nil {
		parseXrayOnline(b, out)
	}
	req, _ := http.NewRequest("GET", "http://"+hy2API+"/online", nil)
	req.Header.Set("Authorization", hy2APISecret(d))
	if r, err := (&http.Client{Timeout: 5 * time.Second}).Do(req); err == nil {
		defer r.Body.Close()
		var raw json.RawMessage
		if r.StatusCode == 200 && json.NewDecoder(r.Body).Decode(&raw) == nil {
			parseHy2Online(raw, out)
		}
	}
	if b, err := os.ReadFile(filepath.Join(taskDir, "awg-handshakes")); err == nil && d.On("awg") {
		awgOnline(d, b, now, out)
	}
	return out
}

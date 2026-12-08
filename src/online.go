package main

// Who is connected right now. Xray reports client addresses per user and Hysteria
// a number of clients; both are asked when a page needs them. An AmneziaWG client
// sends a keepalive every 25 seconds, so it is online while its received bytes
// grow. Only counts are kept: addresses are never stored or shown.

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

const (
	awgFresh     = 45 * time.Second // longer than the client's keepalive
	awgSample    = 5 * time.Second
	onlineSample = 10 * time.Second
	onlineCache  = 3 * time.Second
)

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

// awgSeen remembers when each AmneziaWG peer last sent anything.
type awgSeen struct {
	mu   sync.Mutex
	rx   map[string]uint64
	last map[string]time.Time
}

func (a *awgSeen) sample(counters map[string][2]uint64, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.rx == nil {
		a.rx, a.last = map[string]uint64{}, map[string]time.Time{}
	}
	for key, v := range counters {
		// A first sighting proves nothing: the bytes may be hours old.
		if old, ok := a.rx[key]; ok && v[0] > old {
			a.last[key] = now
		}
		a.rx[key] = v[0]
	}
}

func (a *awgSeen) online(d *Data, now time.Time, into map[string]online) {
	if d.AWG == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, x := range d.Devices {
		if !d.Has(x, "awg") {
			continue
		}
		if t, ok := a.last[wgPublic(d.AWG.deviceKey(x))]; ok && now.Sub(t) < awgFresh {
			o := into[x.ID]
			o.AWG = 1
			into[x.ID] = o
		}
	}
}

// watchAWG samples the counters written by the root helper.
func (s *server) watchAWG() {
	for now := range time.Tick(awgSample) {
		if b, err := os.ReadFile(filepath.Join(taskDir, "awg-transfer")); err == nil {
			s.awg.sample(parseAWGTransfer(b), now)
		}
	}
}

func collectOnline(d *Data) map[string]online {
	out := map[string]online{}
	if b, err := exec.Command(xrayBin(), "api", "statsonlineiplist", "--server="+xrayAPI, "-all").Output(); err == nil {
		parseXrayOnline(b, out)
	}
	req, _ := http.NewRequest("GET", "http://"+hy2API+"/online", nil)
	req.Header.Set("Authorization", hy2APISecret(d))
	if r, err := (&http.Client{Timeout: 2 * time.Second}).Do(req); err == nil {
		defer r.Body.Close()
		var raw json.RawMessage
		if r.StatusCode == 200 && json.NewDecoder(r.Body).Decode(&raw) == nil {
			parseHy2Online(raw, out)
		}
	}
	return out
}

// refreshOnline asks the VPN servers, at most once in a few seconds and without
// holding the panel lock.
func (s *server) refreshOnline() {
	s.asking.Lock()
	defer s.asking.Unlock()
	if time.Since(s.asked) < onlineCache {
		return
	}
	s.mu.Lock()
	data := s.data
	s.mu.Unlock()
	got := collectOnline(data)
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.awg.online(s.data, now, got)
	s.online, s.asked = got, now
	if s.mon != nil {
		var sum online
		for _, x := range s.data.Devices {
			if o := got[x.ID]; !x.Disabled {
				sum.VLESS, sum.Hy2, sum.AWG = sum.VLESS+o.VLESS, sum.Hy2+o.Hy2, sum.AWG+o.AWG
			}
		}
		s.mon.connected(sum)
	}
}

// watchOnline keeps the history of connections while no page is open.
func (s *server) watchOnline() {
	for range time.Tick(onlineSample) {
		s.refreshOnline()
	}
}

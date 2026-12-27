package main

// Per-device traffic. Xray and Hysteria keep counters since their start; the panel
// reads and resets them every half minute and adds them up in traffic.json.

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	xrayAPI    = "127.0.0.1:10085"
	hy2API     = "127.0.0.1:10086"
	trafficInt = 30 * time.Second
)

func hy2APISecret(d *Data) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("hy2-api:"+d.EncPriv)))[:32]
}

// use is the traffic of one device, seen from the device: Down is what it received.
type use struct {
	Up        uint64    `json:"up"`
	Down      uint64    `json:"down"`
	Month     string    `json:"month"`
	MonthUp   uint64    `json:"month_up"`
	MonthDown uint64    `json:"month_down"`
	Seen      time.Time `json:"seen"`
}

type meter struct {
	dayFile string
	days    ledger

	mu   sync.Mutex
	path string
	use  map[string]use
}

func newTraffic(dir string) *meter {
	t := &meter{path: filepath.Join(dir, "traffic.json"), use: map[string]use{}}
	if b, err := os.ReadFile(t.path); err == nil {
		if json.Unmarshal(b, &t.use) != nil || t.use == nil {
			t.use = map[string]use{}
		}
	}
	t.loadDays(dir)
	return t
}

type delta map[string][2]uint64 // device id -> up, down

func (t *meter) add(d delta, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	changed := false
	for id, v := range d {
		if v[0] == 0 && v[1] == 0 {
			continue
		}
		u := t.use[id]
		if m := now.Format("2006-01"); u.Month != m {
			u.Month, u.MonthUp, u.MonthDown = m, 0, 0
		}
		u.Up, u.Down, u.MonthUp, u.MonthDown, u.Seen = u.Up+v[0], u.Down+v[1], u.MonthUp+v[0], u.MonthDown+v[1], now
		t.use[id], changed = u, true
	}
	if changed {
		b, _ := json.Marshal(t.use)
		writeAtomic(t.path, b, 0o600)
	}
}

// get returns the counters with the month reset if it has passed.
func (t *meter) get(id string, now time.Time) use {
	if t == nil {
		return use{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	u := t.use[id]
	if u.Month != now.Format("2006-01") {
		u.MonthUp, u.MonthDown = 0, 0
	}
	return u
}

// parseXrayStats reads the output of "xray api statsquery". Names look like
// user>>>ID>>>traffic>>>uplink.
func parseXrayStats(b []byte, into delta) error {
	var out struct {
		Stat []struct {
			Name  string      `json:"name"`
			Value json.Number `json:"value"`
		} `json:"stat"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	for _, s := range out.Stat {
		p := strings.Split(s.Name, ">>>")
		n, err := s.Value.Int64()
		if len(p) != 4 || p[0] != "user" || err != nil || n < 0 {
			continue
		}
		v := into[p[1]]
		switch p[3] {
		case "uplink":
			v[0] += uint64(n)
		case "downlink":
			v[1] += uint64(n)
		}
		into[p[1]] = v
	}
	return nil
}

// parseHy2Stats reads GET /traffic of Hysteria: tx is what the client sent.
func parseHy2Stats(b []byte, into delta) error {
	var out map[string]struct{ Tx, Rx uint64 }
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	for id, s := range out {
		v := into[id]
		v[0], v[1] = v[0]+s.Tx, v[1]+s.Rx
		into[id] = v
	}
	return nil
}

func collect(secret string) delta {
	d := delta{}
	if out, err := exec.Command(xrayBin(), "api", "statsquery", "--server="+xrayAPI, "-pattern", "user>>>", "-reset=true").Output(); err == nil {
		parseXrayStats(out, d)
	}
	req, _ := http.NewRequest("GET", "http://"+hy2API+"/traffic?clear=1", nil)
	req.Header.Set("Authorization", secret)
	if r, err := (&http.Client{Timeout: 5 * time.Second}).Do(req); err == nil {
		defer r.Body.Close()
		var raw json.RawMessage
		if r.StatusCode == 200 && json.NewDecoder(r.Body).Decode(&raw) == nil {
			parseHy2Stats(raw, d)
		}
	}
	return d
}

func size(n uint64) string {
	u := []string{"Б", "КБ", "МБ", "ГБ", "ТБ"}
	f, i := float64(n), 0
	for f >= 1024 && i < len(u)-1 {
		f, i = f/1024, i+1
	}
	if i > 0 && f < 10 {
		return fmt.Sprintf("%.1f %s", f, u[i])
	}
	return fmt.Sprintf("%.0f %s", f, u[i])
}

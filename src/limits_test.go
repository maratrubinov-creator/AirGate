package main

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLimitHit(t *testing.T) {
	x := Device{Expires: "2026-12-20", QuotaGB: 1}
	if limitHit(x, use{}, "2026-12-20") != "" {
		t.Fatal("the last day still counts")
	}
	if limitHit(x, use{}, "2026-12-21") != "expired" {
		t.Fatal("the day after must end access")
	}
	if limitHit(x, use{MonthUp: gib / 2, MonthDown: gib / 2}, "2026-12-01") != "quota" {
		t.Fatal("the quota must end access")
	}
	if limitHit(Device{}, use{MonthUp: 1 << 50}, "2099-01-01") != "" {
		t.Fatal("no limits, no end")
	}
}

func TestLimitsSwitchAndRestore(t *testing.T) {
	dir := t.TempDir()
	d := NewData("vpn.example.com", "pw")
	d.Devices = append(d.Devices, Device{ID: "u1", Name: "a", UUID: "00000000-0000-4000-8000-000000000001", Token: "t1", QuotaGB: 1}, Device{ID: "u2", Name: "b", UUID: "00000000-0000-4000-8000-000000000002", Token: "t2", Disabled: true})
	s := &server{dir: dir, data: d, sessions: map[string]session{}, traffic: newTraffic(dir)}
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	s.traffic.add(delta{"u1": {gib, gib}}, now)
	change := s.limitChange(now)
	if change == nil {
		t.Fatal("the quota is gone, the user must be switched off")
	}
	change(s.data)
	if !s.data.Devices[0].Disabled || s.data.Devices[0].Cut != "quota" {
		t.Fatalf("%+v", s.data.Devices[0])
	}
	if s.data.Devices[1].Cut != "" || !s.data.Devices[1].Disabled {
		t.Fatal("a user switched off by hand must be left alone")
	}
	if s.limitChange(now) != nil {
		t.Fatal("nothing more to do")
	}
	next := now.AddDate(0, 1, 0)
	if c := s.limitChange(next); c != nil {
		c(s.data)
	} else {
		t.Fatal("a new month brings the user back")
	}
	if s.data.Devices[0].Disabled || s.data.Devices[0].Cut != "" || !s.data.Devices[1].Disabled {
		t.Fatalf("%+v", s.data.Devices)
	}
}

func TestSubscriberPage(t *testing.T) {
	dir := t.TempDir()
	d := NewData("vpn.example.com", "pw")
	d.Devices = []Device{{ID: "u1", Name: "Anna", UUID: "00000000-0000-4000-8000-000000000001", Token: "00112233445566778899aabbccddeeff", Expires: "2027-01-31", QuotaGB: 50}}
	s := &server{dir: dir, data: d, sessions: map[string]session{}, traffic: newTraffic(dir), clients: newRegistry(dir), mon: newMonitor()}
	page := s.subscriberPage(d.Devices[0], time.Now())
	for _, want := range []string{"Anna", "2027-01-31", "из 50 ГБ", "/s/00112233445566778899aabbccddeeff"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Contains(page, "<script") {
		t.Fatal("the page must run no scripts")
	}
	r := httptest.NewRequest("GET", "/s/00112233445566778899aabbccddeeff?page", nil)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("%d %s", w.Code, w.Header().Get("Content-Type"))
	}
	r = httptest.NewRequest("GET", "/s/00112233445566778899aabbccddeeff", nil)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if strings.Contains(w.Body.String(), "<html") {
		t.Fatal("apps must still get the plain subscription")
	}
}

func TestAWGKeyAndName(t *testing.T) {
	d := NewData("vpn.example.com", "pw")
	d.enableAWG("2.0")
	x := Device{ID: "u1", Name: "Анна phone", UUID: "00000000-0000-4000-8000-000000000001", Token: "t", Num: 2}
	key := awgVPNKey(d, x)
	if !strings.HasPrefix(key, "vpn://") {
		t.Fatal(key)
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(key, "vpn://"))
	if err != nil || len(raw) < 6 {
		t.Fatal(err)
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw[4:]))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(zr)
	if int(binary.BigEndian.Uint32(raw[:4])) != len(body) {
		t.Fatal("the length header must be the size of the JSON")
	}
	var env struct {
		Containers []struct {
			Container string                     `json:"container"`
			AWG       map[string]json.RawMessage `json:"awg"`
		} `json:"containers"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(body, &env); err != nil || len(env.Containers) != 1 || env.Containers[0].Container != "amnezia-awg" || env.Description != "vpn_Анна phone" {
		t.Fatalf("%v %+v", err, env)
	}
	if _, ok := env.Containers[0].AWG["last_config"]; !ok {
		t.Fatal("last_config is what the application reads")
	}
	if strings.Contains(string(body), "$PRIMARY_DNS") == false {
		t.Fatal("the DNS placeholders are expected in the config text")
	}
	if got := awgFileName(d, x); !strings.Contains(got, `filename="vpn_phone.conf"`) || !strings.Contains(got, "UTF-8''") {
		t.Fatal(got)
	}
}

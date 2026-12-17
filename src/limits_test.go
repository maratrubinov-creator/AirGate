package main

import (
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

package main

import (
	"testing"
	"time"
)

func TestDailyTraffic(t *testing.T) {
	dir := t.TempDir()
	m := newTraffic(dir)
	users := []Device{{ID: "a"}, {ID: "b"}}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for i := 32; i >= 0; i-- {
		m.recordDay(now.AddDate(0, 0, -i), delta{"a": {10, 4}, "b": {0, 6}}, users, map[string]online{"a": {VLESS: 2}, "b": {Hy2: 1}})
	}
	m = newTraffic(dir)
	total, one := m.history(now, ""), m.history(now, "a")
	if total.Week != size(140) || total.Total != size(600) || total.Peak != 3 || len(m.days) != 30 || len(one.Rows) != 30 || one.Rows[0].Bytes != 14 || one.Peak != 2 {
		t.Fatal("wrong totals, retention or peak")
	}
}

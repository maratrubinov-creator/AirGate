package main

import (
	"testing"
	"time"
)

func TestTraffic(t *testing.T) {
	d := delta{}
	// int64 values arrive as strings or numbers; zero values are omitted.
	if err := parseXrayStats([]byte(`{"stat":[{"name":"user>>>aa>>>traffic>>>uplink","value":"100"},{"name":"user>>>aa>>>traffic>>>downlink","value":900},{"name":"user>>>bb>>>traffic>>>uplink"},{"name":"inbound>>>x>>>traffic>>>uplink","value":5}]}`), d); err != nil {
		t.Fatal(err)
	}
	if err := parseHy2Stats([]byte(`{"aa":{"tx":1,"rx":2}}`), d); err != nil {
		t.Fatal(err)
	}
	if d["aa"] != [2]uint64{101, 902} || len(d) != 1 {
		t.Fatal(d)
	}
	dir := t.TempDir()
	tr := newTraffic(dir)
	nov := time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC)
	tr.add(d, nov)
	dec := nov.Add(2 * time.Hour)
	if u := tr.get("aa", dec); u.MonthUp != 0 || u.Up != 101 {
		t.Fatal("month must reset", u)
	}
	tr.add(delta{"aa": {1, 1}}, dec)
	if u := newTraffic(dir).get("aa", dec); u.Up != 102 || u.MonthUp != 1 || u.MonthDown != 1 {
		t.Fatal("saved", u)
	}
	if size(1536) != "1.5 КБ" || size(5) != "5 Б" {
		t.Fatal(size(1536), size(5))
	}
}

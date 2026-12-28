package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSeriesCacheLifetime(t *testing.T) {
	mon := newMonitor()
	mon.take(time.Now().Add(-sampleEvery))
	mon.history = []sample{{mCPU: 35}}
	mon.taken = 1
	first := mon.snapshot([]string{"cpu:120", "cpu:137"})
	again := mon.snapshot([]string{"cpu:120"})
	if len(mon.cache) != 1 || first.Series["cpu:137"].Avg != 35 || &first.Series["cpu:120"].P[0] != &again.Series["cpu:120"].P[0] {
		t.Fatal("expected one reused series and one uncached custom period")
	}
	mon.take(time.Now())
	if len(mon.cache) != 0 {
		t.Fatal("stale series after sample")
	}
	next := mon.snapshot([]string{"cpu:120"})
	if len(next.Series["cpu:120"].P) != 2 || len(first.Series["cpu:120"].P) != 1 {
		t.Fatal("invalid series lifetime")
	}
}

func TestSharedListDialogs(t *testing.T) {
	d := NewData("example.org", "test")
	d.Devices = []Device{{ID: "aa", Name: "Anna"}, {ID: "bb", Name: "Bob"}}
	s := &server{dir: t.TempDir(), data: d}
	w := httptest.NewRecorder()
	s.show(w, httptest.NewRequest("GET", "/users", nil), view{Tab: "users", Data: d})
	body := w.Body.String()
	if strings.Count(body, `<template id="row-actions">`) != 1 || strings.Count(body, `<details class="menu">`) != len(d.Devices) {
		t.Fatal("expected one set of actions and a menu on each row")
	}
	for _, device := range d.Devices {
		if !strings.Contains(body, `data-row="`+device.ID+`"`) || !strings.Contains(body, `href="`+s.base()+"user/"+device.ID+`"`) {
			t.Fatal("wrong list row", device.ID)
		}
	}
	for _, id := range []string{"ren-list", "del-list"} {
		if strings.Count(body, `id="`+id+`"`) != 1 || strings.Count(body, `popovertarget="`+id+`" data-edit`) != 1 {
			t.Fatal("wrong dialog or trigger count", id)
		}
	}
}

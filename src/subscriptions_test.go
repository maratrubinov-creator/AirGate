package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSubscriptionPolicy(t *testing.T) {
	d := NewData("example.org", "pw")
	d.Devices = []Device{{ID: "aa", Name: "Demo", UUID: newUUID(), Token: "aaaaaaaa"}}
	s := &server{data: d, dir: t.TempDir()}
	set := func(body string) error {
		r := httptest.NewRequest("POST", "/subscription", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return subscriptionPolicy(&post{s: s, id: "aa", r: r})
	}
	if set("hours=0") == nil || set("hours=6&pause=yes&title=Demo") != nil {
		t.Fatal("policy validation")
	}
	for _, tail := range []string{"", "?page", "?clash"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "/s/aaaaaaaa"+tail, nil))
		if w.Code != 404 {
			t.Fatal("paused subscription")
		}
	}
	if set("hours=6&until=2027-01-02") != nil {
		t.Fatal("resume")
	}
	x := s.data.Devices[0]
	end := time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC)
	if !x.acceptsSubscription(end.Add(-time.Second), time.UTC) || x.acceptsSubscription(end, time.UTC) || x.Disabled || x.UUID != d.Devices[0].UUID {
		t.Fatal("cutoff or key changed")
	}
	h := http.Header{}
	profileHeaders(h, d, x, use{})
	if h.Get("Profile-Update-Interval") != "6" {
		t.Fatal("interval")
	}
}

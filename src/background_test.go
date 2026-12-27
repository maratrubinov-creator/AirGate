package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBackgroundSwitch(t *testing.T) {
	dir := t.TempDir()
	stub := dir + "/xray"
	os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	t.Setenv("XRAY_BIN", stub)
	certDir = dir
	old := applyDelay
	applyDelay = 200 * time.Millisecond
	defer func() { applyDelay = old }()
	d := NewData("example.org", "pw")
	d.Devices = []Device{{ID: "aa", Name: "a", UUID: "uuid-a", Token: "01"}}
	s := &server{dir: dir, data: d, sessions: map[string]session{sid("x"): {"c", time.Now().Add(time.Hour)}}}
	req := func(method, path string, form url.Values, bg bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, s.base()+path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: "s", Value: "x"})
		if bg {
			r.Header.Set("X-Panel", "bg")
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	send := func(path string, form url.Values) int {
		form.Set("csrf", "c")
		return req("POST", path, form, true).Code
	}
	if send("toggle", url.Values{"id": {"aa"}, "on": {"0"}}) != 204 || send("userproto", url.Values{"id": {"aa"}, "p": {"vision"}, "on": {"0"}}) != 204 {
		t.Fatal("must answer at once")
	}
	if send("toggle", url.Values{"id": {"zz"}, "on": {"0"}}) != 400 || send("delete", url.Values{"id": {"aa"}}) != 400 {
		t.Fatal("only known switches run in the background")
	}
	s.mu.Lock()
	early := s.data.Devices[0].Disabled
	s.mu.Unlock()
	if early {
		t.Fatal("applied before the answer could leave")
	}
	if !strings.Contains(req("GET", "users", nil, false).Body.String(), "отключён") {
		t.Fatal("a page must show the new position")
	}
	time.Sleep(600 * time.Millisecond)
	s.mu.Lock()
	x := s.data.Devices[0]
	s.mu.Unlock()
	if !x.Disabled || x.Allows("vision") {
		t.Fatal("not applied", x)
	}
	os.WriteFile(stub, []byte("#!/bin/sh\necho broken; exit 1\n"), 0o755)
	send("toggle", url.Values{"id": {"aa"}, "on": {"1"}})
	time.Sleep(600 * time.Millisecond)
	s.mu.Lock()
	batch := s.queue.results[len(s.queue.results)-1].id
	s.mu.Unlock()
	if !strings.Contains(req("GET", "online", nil, false).Body.String(), "Не применено") {
		t.Fatal("a failure must reach the page")
	}
	for range 2 {
		if req("GET", "switch-result?id="+batch, nil, false).Code != http.StatusConflict {
			t.Fatal("another tab consumed the result")
		}
	}
}

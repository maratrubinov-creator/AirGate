package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPanelReadIsolation(t *testing.T) {
	s := &server{
		dir: t.TempDir(), data: NewData("example.org", "test"), mon: newMonitor(),
		sessions: map[string]session{sid("bench"): {"csrf", time.Now().Add(time.Hour)}},
	}
	get := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", s.base()+path, nil)
		r.AddCookie(&http.Cookie{Name: "s", Value: "bench"})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	old := asked
	defer func() { asked = old }()
	entered, resume, done := make(chan struct{}, 1), make(chan struct{}), make(chan struct{})
	asked = func(string, string) string {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-resume
		return ""
	}
	go func() {
		defer close(done)
		get("settings?part=updates")
	}()
	defer func() { close(resume); <-done }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("version check did not start")
	}
	results := make(chan bool, 1)
	go func() {
		stats := get("stats?q=cpu:120")
		page := get("settings?part=password")
		results <- stats.Code == 200 && strings.Contains(stats.Body.String(), "cpu:120") &&
			page.Code == 200 && strings.Contains(page.Body.String(), "Сменить пароль")
	}()
	select {
	case ok := <-results:
		if !ok {
			t.Error("incomplete concurrent response")
		}
	case <-time.After(3 * time.Second):
		t.Error("unrelated page blocked by version check")
	}
}

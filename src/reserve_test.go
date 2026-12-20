package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestReserve(t *testing.T) {
	d := NewData("vpn.example.org", "pw")
	d.Devices = []Device{{ID: "aa", Name: "a", UUID: "uuid-a", Token: "01"}}
	c := string(serverConfig(d))
	if len(d.Reserve) != 24 || !strings.Contains(c, `"path": "`+d.reservePath()+`"`) || !strings.Contains(c, "X-Reserve") {
		t.Fatal(c)
	}
	var found string
	for _, l := range links(d, d.Devices[0]) {
		if l.Title == reserveTitle {
			found = l.URL
		}
	}
	if !strings.Contains(found, "security=tls") || strings.Contains(found, "flow=") || strings.Contains(found, "pbk=") {
		t.Fatal(found)
	}
	s := &server{dir: t.TempDir(), data: d, sessions: map[string]session{sid("x"): {"c", time.Now().Add(time.Hour)}}, mon: newMonitor()}
	s.traffic, s.clients = newTraffic(s.dir), newRegistry(s.dir)
	for path, want := range map[string]string{"protocols": "Запасной вход", "user/aa": "path=" + url.QueryEscape(d.reservePath())} {
		r := httptest.NewRequest("GET", s.base()+path, nil)
		r.AddCookie(&http.Cookie{Name: "s", Value: "x"})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if !strings.Contains(w.Body.String(), want) {
			t.Fatal(path, w.Code)
		}
	}
	d.SetProtocol("xhttptls", false)
	if got := string(serverConfig(d)); strings.Count(got, "uuid-a") != 2 || !strings.Contains(got, `"xhttptls"`) {
		t.Fatal("switched off: no users, the inbound stays")
	}
	// A copy: pages opened above may still be reading d in the background.
	next := *d
	next.RotateKeys()
	next.fillReserve()
	if next.Reserve != d.Reserve {
		t.Fatal("the first part must not change: Caddy has it")
	}
	if next.reservePath() == d.reservePath() || !strings.HasPrefix(next.reservePath(), "/"+d.Reserve+"/") {
		t.Fatal("new keys must cut off old links")
	}
	next.ReserveTail = ""
	if next.reservePath() != "/"+d.Reserve {
		t.Fatal("links made before 0.50 must keep working")
	}
}

// Without the PROXY header every visitor of the website would look local.
func TestFallbackCarriesAddress(t *testing.T) {
	d := NewData("vpn.example.com", "pw")
	if r := reality(d); r["target"] != realityTarget || r["xver"] != 2 {
		t.Fatal(r["target"], r["xver"])
	}
}

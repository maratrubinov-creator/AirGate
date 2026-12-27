package main

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestProfileFragments(t *testing.T) {
	d := NewData("example.org", "test")
	d.Devices = []Device{{ID: "aa", Name: "Demo", UUID: newUUID(), Token: randHex(16)}}
	s := &server{
		dir: t.TempDir(), data: d, asked: time.Now().Add(time.Hour),
		sessions: map[string]session{sid("bench"): {"csrf", time.Now().Add(time.Hour)}},
	}
	get := func(query string, auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", s.base()+"user/aa"+query, nil)
		if auth {
			r.AddCookie(&http.Cookie{Name: "s", Value: "bench"})
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	page := get("", true).Body.String()
	if !strings.Contains(page, `data-lazy-qr="sub"`) || !strings.Contains(page, `data-box="vision"`) {
		t.Fatal("missing deferred QR or profile")
	}
	part := get("?profiles=1", true).Body.String()
	if !strings.Contains(part, `data-box="clash"`) || !strings.Contains(part, `data-box="vision"`) || strings.Contains(part, "<main>") || len(part) >= len(page) {
		t.Fatal("invalid fragment")
	}
	for _, query := range []string{"?qr=sub", "?profiles=1"} {
		w := get(query, false)
		if w.Header().Get("Content-Type") == "image/svg+xml" || strings.Contains(w.Body.String(), "data-box=\"vision\"") {
			t.Fatal("missing authentication")
		}
	}
	if get("?qr=unknown", true).Code != 404 {
		t.Fatal("unknown code accepted")
	}
	if _, err := exec.LookPath("qrencode"); err == nil {
		for _, id := range []string{"sub", "vision-0"} {
			w := get("?qr="+id, true)
			if w.Code != 200 || w.Header().Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(w.Body.String(), "<svg") {
				t.Fatal("missing QR for", id)
			}
		}
	}
}

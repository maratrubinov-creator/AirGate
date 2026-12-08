package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestSignInSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	d := NewData("example.org", "pw")
	start := func() *server {
		return &server{dir: dir, data: d, sessions: loadSessions(dir, d.PassSalt), clients: newRegistry(dir), traffic: newTraffic(dir)}
	}
	var cookie *http.Cookie
	call := func(s *server, method, path string, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, s.base()+path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	signedIn := func(s *server) bool {
		return strings.Contains(call(s, "GET", "task", nil).Header().Get("Content-Type"), "json")
	}
	s := start()
	cookie = call(s, "POST", "login", url.Values{"password": {"pw"}}).Result().Cookies()[0]
	b, err := os.ReadFile(dir + "/sessions.json")
	if err != nil || strings.Contains(string(b), cookie.Value) {
		t.Fatal("the cookie must not be stored", err)
	}
	if st, _ := os.Stat(dir + "/sessions.json"); st.Mode().Perm() != 0o600 {
		t.Fatal("mode", st.Mode())
	}
	again := start()
	if !signedIn(again) {
		t.Fatal("restart signed out")
	}
	csrf := again.sessions[sid(cookie.Value)].csrf
	call(again, "POST", "logout", url.Values{"csrf": {csrf}})
	if signedIn(again) || signedIn(start()) {
		t.Fatal("logout must last")
	}
	s = start()
	cookie = call(s, "POST", "login", url.Values{"password": {"pw"}}).Result().Cookies()[0]
	d.SetPassword("another password") // as "vpnpanel passwd" does
	if signedIn(start()) {
		t.Fatal("a new password must sign everyone out")
	}
}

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

func TestNewLinkAndRename(t *testing.T) {
	dir := t.TempDir()
	stub := dir + "/xray"
	os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	t.Setenv("XRAY_BIN", stub)
	d := NewData("example.org", "pw")
	d.Devices = []Device{{ID: "aa", Name: "a", UUID: "uuid-a", Token: "01"}}
	s := &server{dir: dir, data: d, sessions: map[string]session{sid("x"): {"c", time.Now().Add(time.Hour)}}, clients: newRegistry(dir)}
	req := func(method, path string, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("User-Agent", "Happ/1")
		r.AddCookie(&http.Cookie{Name: "s", Value: "x"})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	post := func(path string, form url.Values) string {
		form.Set("csrf", "c")
		return req("POST", s.base()+path, form).Header().Get("Location")
	}
	if req("GET", "/s/01", nil).Code != 200 || len(s.clients.of("aa")) != 1 {
		t.Fatal("subscription")
	}
	post("newlink", url.Values{"id": {"aa"}})
	if s.data.Devices[0].Token != "01" {
		t.Fatal("needs confirmation")
	}
	if got := post("newlink", url.Values{"id": {"aa"}, "sure": {"yes"}}); got != s.base()+"user/aa" {
		t.Fatal(got)
	}
	x := s.data.Devices[0]
	if x.Token == "01" || x.UUID != "uuid-a" || req("GET", "/s/01", nil).Code != 404 || req("GET", "/s/"+x.Token, nil).Code != 200 {
		t.Fatal("only the link changes")
	}
	post("newlink", url.Values{"id": {"aa"}, "sure": {"yes"}, "keys": {"yes"}})
	if s.data.Devices[0].UUID == "uuid-a" || len(s.clients.of("aa")) != 0 {
		t.Fatal("keys must change and the device list reset")
	}
	if got := post("rename", url.Values{"id": {"aa"}, "name": {"Из списка"}, "from": {"list"}}); got != s.base()+"users" {
		t.Fatal(got)
	}
	if got := post("rename", url.Values{"id": {"aa"}, "name": {"Со страницы"}, "from": {"user"}}); got != s.base()+"user/aa" {
		t.Fatal(got)
	}
	for _, page := range []string{"users", "user/aa"} {
		body := req("GET", s.base()+page, nil).Body.String()
		target := "aa"
		if page == "users" {
			target = "list"
			if !strings.Contains(body, `data-row="aa"`) || !strings.Contains(body, `popovertarget="ren-list"`) || !strings.Contains(body, `popovertarget="del-list"`) {
				t.Fatal("missing user row or shared dialog trigger")
			}
		}
		if !strings.Contains(body, `id="ren-`+target+`"`) || !strings.Contains(body, `id="del-`+target+`"`) {
			t.Fatal("dialogs on", page)
		}
	}
}

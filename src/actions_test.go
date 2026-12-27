package main

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Every form of the pages has an action behind it.
func TestFormsHaveActions(t *testing.T) {
	found := regexp.MustCompile(`action="(?:{{[$]?[.]Base}}|{{[$]base}})([a-z]+)"`).FindAllStringSubmatch(pageHTML, -1)
	if len(found) < 20 {
		t.Fatal("the forms of the page were not recognised", len(found))
	}
	for _, f := range found {
		if _, ok := actions[f[1]]; !ok && f[1] != "login" {
			t.Error("no action for the form", f[1])
		}
	}
}

// Every button of the panel: where it leads when it works, and on which tab the
// message appears when it does not.
func TestActions(t *testing.T) {
	// post sends one form to a fresh signed-in panel. With broken set, nothing
	// can be written, so whatever changes something fails.
	post := func(t *testing.T, action string, form url.Values, broken bool) (*httptest.ResponseRecorder, string) {
		dir := t.TempDir()
		stub := dir + "/xray"
		os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755)
		t.Setenv("XRAY_BIN", stub)
		certDir, taskDir, siteDir = dir, t.TempDir(), t.TempDir()
		os.WriteFile(dir+"/cert.pem", nil, 0o600)
		os.WriteFile(dir+"/key.pem", nil, 0o600)
		d := NewData("example.org", "pw")
		d.Devices = []Device{{ID: "aa", Name: "x", UUID: newUUID(), Token: randHex(16)}}
		d.enableAWG("3.1")
		if broken {
			dir += "/xray/no" // below a file
		}
		s := &server{dir: dir, data: d, mon: newMonitor(), sessions: map[string]session{sid("c"): {"token", time.Now().Add(time.Hour)}}}
		form.Set("csrf", "token")
		body, kind := form.Encode(), "application/x-www-form-urlencoded"
		if action == "siteupload" { // a form with a file
			var b bytes.Buffer
			m := multipart.NewWriter(&b)
			m.WriteField("csrf", "token")
			m.Close()
			body, kind = b.String(), m.FormDataContentType()
		}
		r := httptest.NewRequest("POST", s.base()+action, strings.NewReader(body))
		r.Header.Set("Content-Type", kind)
		r.AddCookie(&http.Cookie{Name: "s", Value: "c"})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w, s.base()
	}
	f := func(pairs string) url.Values {
		v, err := url.ParseQuery(pairs)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	const pass = "old=pw&new=0123456789&again=0123456789"
	for _, c := range []struct{ action, form, to string }{
		{"add", "name=y", "users"},
		{"toggle", "id=aa", "users"},
		{"toggle", "id=aa&back=user", "user/aa"},
		{"delete", "id=aa&sure=yes", "users"},
		{"rename", "id=aa&name=y", "user/aa"},
		{"rename", "id=aa&name=y&from=list", "users"},
		{"newlink", "id=aa&sure=yes", "user/aa"},
		{"newlink", "id=aa", "users"},
		{"userproto", "id=aa&p=xhttp&on=0", "user/aa"},
		{"userproto", "id=no", "users"},
		{"forget", "id=aa&key=k", "user/aa"},
		{"protocol", "p=vision&on=0", "protocols"},
		{"password", pass, "settings?changed"},
		{"expert", "do=on", "settings?part=expert"},
		{"hyinstall", "sure=yes", "protocols"},
		{"awginstall", "sure=yes", "protocols"},
		{"awg", "port=31000&mtu=1280&version=3.1&dns=1.1.1.1", "protocols"},
		{"hysteria", "", "protocols"},
		{"xhttp", "mode=auto&mux=0&path=%2Fabcdef", "protocols"},
		{"telegram", "", "protocols"},
		{"sitebuild", "", "site?done"},
		{"siterestore", "", "site?part=restore&done"},
		{"restartweb", "", "site?part=certs&done"},
		{"maintain", "do=check", "settings"},
		{"vpn", "sure=yes&on=0", "settings?part=services"},
		{"density", "on=1", "settings?part=density"},
		{"backupnow", "", "settings?part=system"},
		{"timezone", "zone=Europe%2FSamara", "settings?part=system"},
		{"fingerprint", "fp=" + fingerprints[0], "protocols"},
		{"rotate", "sure=yes", "protocols"},
		{"logout", "", ""},
		{"nonsense", "", ""},
	} {
		w, base := post(t, c.action, f(c.form), false)
		if got := w.Header().Get("Location"); w.Code != http.StatusSeeOther || got != base+c.to {
			t.Errorf("%s %q: %d %q, want %q", c.action, c.form, w.Code, strings.TrimPrefix(got, base), c.to)
		}
	}
	current := regexp.MustCompile(`href="[^"]*/([a-z]*)" aria-current="page"`)
	for _, c := range []struct{ action, form, tab string }{
		{"add", "name=y", "users"},
		{"add", "name=++", "users"},
		{"rename", "id=aa&name=++", "users"},
		{"toggle", "id=aa", "users"},
		{"delete", "id=aa&sure=yes", "users"},
		{"rename", "id=aa&name=y", "users"},
		{"newlink", "id=aa&sure=yes", "users"},
		{"userproto", "id=aa&p=xhttp&on=0", "users"},
		{"protocol", "p=vision&on=0", "protocols"},
		{"password", pass, "settings"},
		{"density", "on=1", "settings"},
		{"hyinstall", "sure=yes", "protocols"},
		{"awginstall", "sure=yes", "protocols"},
		{"awg", "port=31000&mtu=1280&version=3.1&dns=1.1.1.1", "protocols"},
		{"hysteria", "", "protocols"},
		{"xhttp", "mode=auto&mux=0", "protocols"},
		{"telegram", "sure=yes&do=on&web=tg.example.org", "protocols"},
		{"sitebuild", "sure=yes", "site"},
		{"siteupload", "", "site"},
		{"siterestore", "sure=yes&from=previous", "site"},
		{"restartweb", "", "site"},
		{"maintain", "do=check", "settings"},
		{"vpn", "sure=yes&on=0", "settings"},
		{"fingerprint", "fp=" + fingerprints[0], "protocols"},
		{"rotate", "sure=yes", "protocols"},
	} {
		w, _ := post(t, c.action, f(c.form), true)
		body := w.Body.String()
		m := current.FindStringSubmatch(body)
		got := "?"
		if m != nil {
			got = m[1]
			if !strings.HasSuffix(m[0], `/`+got+`" aria-current="page"`) || len(got) > 12 {
				got = "" // the root tab: its link ends with the secret path
			}
		}
		if !strings.Contains(body, "Не применено") || got != c.tab {
			t.Errorf("%s failing: %d tab %q, want %q", c.action, w.Code, got, c.tab)
		}
	}
	for action, kind := range map[string]string{"export": "application/json", "sitepreview": "text/html; charset=utf-8"} {
		if w, _ := post(t, action, url.Values{}, false); w.Code != 200 || w.Header().Get("Content-Type") != kind {
			t.Errorf("%s: %d %s", action, w.Code, w.Header().Get("Content-Type"))
		}
	}
}

func TestPanelDensity(t *testing.T) {
	dir := t.TempDir()
	d := NewData("example.org", "pw")
	if err := save(dir, d); err != nil {
		t.Fatal(err)
	}
	s := &server{dir: dir, data: d, mon: newMonitor(), sessions: map[string]session{sid("c"): {"token", time.Now().Add(time.Hour)}}}
	change := func(value string) error {
		r := httptest.NewRequest("POST", "/density", strings.NewReader("on="+value))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return setDensity(&post{s: s, r: r})
	}
	check := func(want bool) {
		t.Helper()
		got, err := load(dir)
		if err != nil || got.Compact != want || s.data.Compact != want || got.PanelPath != d.PanelPath {
			t.Fatalf("density: want %v on disk and in memory, unchanged panel path, err=%v", want, err)
		}
		// A fresh page request uses the saved mode, without browser storage.
		r := httptest.NewRequest("GET", s.base()+"settings?part=density", nil)
		r.AddCookie(&http.Cookie{Name: "s", Value: "c"})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		page := w.Body.String()
		if w.Code != 200 || !strings.Contains(page, `id="density-label"`) ||
			strings.Contains(page, `<body class="app compact">`) != want ||
			strings.Contains(page, `aria-describedby="density-info" aria-checked="true"`) != want {
			t.Fatalf("unexpected density on settings page, want %v", want)
		}
	}
	check(false)
	if err := change("1"); err != nil {
		t.Fatal(err)
	}
	check(true)
	if err := change("bad"); err == nil {
		t.Fatal("invalid density accepted")
	}
	s.dir = dir + "/data.json/missing"
	if err := change("0"); err == nil {
		t.Fatal("write failure ignored")
	}
	check(true)
	s.dir = dir
	if err := change("0"); err != nil {
		t.Fatal(err)
	}
	check(false)
}

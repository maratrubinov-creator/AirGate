package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestExpertMode(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/xray", []byte("#!/bin/sh\nexit 0\n"), 0o755)
	t.Setenv("XRAY_BIN", dir+"/xray")
	certDir, taskDir, siteDir = dir, t.TempDir(), t.TempDir()
	os.WriteFile(dir+"/cert.pem", nil, 0o600)
	os.WriteFile(dir+"/key.pem", nil, 0o600)
	os.WriteFile(taskDir+"/awg-ready", nil, 0o600)

	d := NewData("example.org", "pw")
	d.Devices = []Device{{ID: "aa", Name: "x", UUID: newUUID(), Token: randHex(16)}}
	d.enableAWG("2.0")
	s := &server{dir: dir, data: d, mon: newMonitor(), sessions: map[string]session{sid("c"): {"token", time.Now().Add(time.Hour)}}}
	send := func(action, form string) string {
		t.Helper()
		v, err := url.ParseQuery(form)
		if err != nil {
			t.Fatal(err)
		}
		v.Set("csrf", "token")
		r := httptest.NewRequest("POST", s.base()+action, strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: "s", Value: "c"})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Body.String()
	}
	configs := func() [][]byte {
		x := s.data.Devices[0]
		return [][]byte{serverConfig(s.data), hy2Config(s.data), awgServerConfig(s.data),
			[]byte(awgClientConfig(s.data, x)), []byte(subscription(s.data, x))}
	}
	same := func(a, b [][]byte) bool {
		for i := range a {
			if !bytes.Equal(a[i], b[i]) {
				return false
			}
		}
		return true
	}
	base := configs()

	if body := send("tunexhttp", "pad=200-900"); !strings.Contains(body, "Не применено") {
		t.Fatal("expert settings were taken with the mode off")
	}
	send("expert", "do=on")
	for _, part := range settingsParts {
		r := httptest.NewRequest("GET", s.base()+"settings?part="+part.ID, nil)
		r.AddCookie(&http.Cookie{Name: "s", Value: "c"})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		page := w.Body.String()
		if !strings.Contains(page, "</html>") || strings.Contains(page, "Отменить все изменения") != (part.ID == "expert") {
			t.Error("wrong settings tab", part.ID)
		}
	}
	if s.data.Before == nil || !same(base, configs()) {
		t.Fatal("entering expert mode must change nothing")
	}

	// The web server card follows the switch itself, the side panel keeps quiet.
	oldTask := taskDir
	defer func() { taskDir = oldTask }()
	taskDir = t.TempDir()
	os.WriteFile(taskDir+"/result", []byte("running webserver\n"), 0o600)
	os.WriteFile(taskDir+"/log", []byte("== Сертификаты\nждём\n"), 0o600)
	wr := httptest.NewRecorder()
	rq := httptest.NewRequest("GET", s.base()+"site", nil)
	rq.AddCookie(&http.Cookie{Name: "s", Value: "c"})
	s.ServeHTTP(wr, rq)
	if body := wr.Body.String(); !strings.Contains(body, `data-job="`) || strings.Contains(body, `id="job"`) || !strings.Contains(body, "<b>Сертификаты</b>") || strings.Contains(body, `popovertarget="up-web">Переключить`) {
		t.Error("the switch is not followed in its card")
	}
	os.Remove(taskDir + "/result")
	taskDir = oldTask

	// The page shows every expert form and renders to the end.
	r := httptest.NewRequest("GET", s.base()+"protocols", nil)
	r.AddCookie(&http.Cookie{Name: "s", Value: "c"})
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	page := w.Body.String()
	for _, want := range []string{"tunexhttp", "tunevision", "tunetls", "tunehy2", "tuneawg", `name="h4"`, "</html>"} {
		if !strings.Contains(page, want) {
			t.Error("the page lacks", want)
		}
	}

	send("tunexhttp", "pad=200-900&streams=8&keep=30&postsize=500000")
	send("tunevision", "timediff=120")
	send("tunetls", "mode=packet-up&alpn=h2%2Chttp%2F1.1&pad=50-60")
	send("tunehy2", "idle=60&udpidle=120&noudp=yes&nomtu=yes")
	send("tuneawg", "jc=7&jmin=10&jmax=90&s1=20&s2=90&s3=20&s4=8&h1=10-20&h2=30-40&h3=50-60&h4=70&keep=40")
	got := configs()
	for i := range got {
		if bytes.Equal(got[i], base[i]) {
			t.Error("config unchanged", i)
		}
	}
	for _, want := range []string{`"xPaddingBytes": "200-900"`, `"maxTimeDiff": 120000`, `"enabled": false`, `"xPaddingBytes": "50-60"`} {
		if !strings.Contains(string(got[0]), want) {
			t.Error("Xray config lacks", want)
		}
	}
	x := links(s.data, s.data.Devices[0])
	if u, _ := url.Parse(x[0].URL); u.Query().Get("extra") != `{"scMaxEachPostBytes":500000,"xPaddingBytes":"200-900","xmux":{"hKeepAlivePeriod":30,"maxConcurrency":8}}` {
		t.Error("wrong XHTTP extra")
	}

	// Bad values change nothing.
	before := configs()
	for action, form := range map[string]string{
		"tunexhttp":  "pad=900-100",
		"tunevision": "timediff=1",
		"tunetls":    "alpn=h3",
		"tunehy2":    "idle=abc",
		"tuneawg":    "jc=7&jmin=10&jmax=90&s1=20&s2=90&s3=20&s4=8&h1=10-20&h2=15-40&h3=50-60&h4=70",
	} {
		if body := send(action, form); !strings.Contains(body, "Не применено") {
			t.Error("accepted", action, form)
		}
	}
	if !same(before, configs()) {
		t.Error("a refused form changed the configs")
	}

	// Base configuration drops expert values, including typed AmneziaWG ones.
	send("expert", "do=base&sure=yes")
	if !same(base, configs()) {
		t.Error("base configuration differs from the starting one")
	}

	// Undo also returns the ordinary settings, but not old keys.
	send("tunexhttp", "streams=4")
	send("xhttp", "mode=auto&mux=5&path=%2Fabcdef")
	send("rotate", "sure=yes")
	path := s.data.XHTTPPath
	send("expert", "do=undo&sure=yes")
	if s.data.Tune.XConc != 0 || s.data.XMux != 0 || s.data.XMode != "" || s.data.XHTTPPath != path || s.data.Before == nil {
		t.Error("undo is wrong")
	}
	send("expert", "do=keep")
	if s.data.Before != nil {
		t.Error("expert mode is still on")
	}
	if _, err := load(dir); err != nil {
		t.Error(err)
	}
}

package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestFlow(t *testing.T) {
	dir := t.TempDir()
	stub := dir + "/xray"
	os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	t.Setenv("XRAY_BIN", stub)
	certDir = dir
	os.WriteFile(dir+"/cert.pem", nil, 0o600)
	os.WriteFile(dir+"/key.pem", nil, 0o600)
	d := NewData("example.org", "pw")
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	s := &server{dir: dir, data: d, sessions: map[string]session{}}
	s.mon = newMonitor()
	var cookie *http.Cookie
	req := func(method, path string, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	base := s.base()
	if req("GET", "/", nil).Code != 404 || req("GET", "/admin", nil).Code != 404 {
		t.Fatal("panel must be hidden")
	}
	if w := req("POST", base+"add", url.Values{"name": {"x"}}); len(s.data.Devices) != 0 || !strings.Contains(w.Body.String(), "Вход") {
		t.Fatal("anonymous add")
	}
	if strings.Contains(req("GET", base+"stats", nil).Body.String(), `"history"`) {
		t.Fatal("stats need a login")
	}
	if w := req("POST", base+"login", url.Values{"password": {"bad"}}); len(w.Result().Cookies()) != 0 {
		t.Fatal("bad password accepted")
	}
	cookie = req("POST", base+"login", url.Values{"password": {"pw"}}).Result().Cookies()[0]
	if req("POST", base+"add", url.Values{"name": {"x"}, "csrf": {"no"}}).Code != 403 {
		t.Fatal("csrf")
	}
	if !strings.Contains(req("GET", base+"stats", nil).Body.String(), `"history":[]`) {
		t.Fatal("stats")
	}
	body := req("GET", base+"devices", nil).Body.String()
	csrf := regexp.MustCompile(`name="csrf" value="([0-9a-f]+)"`).FindStringSubmatch(body)[1]
	req("POST", base+"add", url.Values{"name": {"<Телефон> #1"}, "csrf": {csrf}})
	req("POST", base+"add", url.Values{"name": {"Ноутбук"}, "csrf": {csrf}})
	if len(s.data.Devices) != 2 {
		t.Fatal("add")
	}
	a, b := s.data.Devices[0], s.data.Devices[1]
	w := req("GET", "/s/"+a.Token, nil)
	raw, err := base64.StdEncoding.DecodeString(w.Body.String())
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(raw), "\n") {
		u, err := url.Parse(l)
		if err != nil || !strings.Contains(u.User.String(), a.UUID) || u.Query().Get("sni") != "example.org" {
			t.Fatal("link", l)
		}
		t.Log(l)
	}
	var cfgTest struct {
		Inbounds []struct {
			Port   int
			Listen string
		}
	}
	rawCfg, _ := os.ReadFile(dir + "/xray.json")
	json.Unmarshal(rawCfg, &cfgTest)
	if len(cfgTest.Inbounds) != 2 || cfgTest.Inbounds[0].Port != 443 || cfgTest.Inbounds[1].Listen != "127.0.0.1" {
		t.Fatal("only 443 may be public")
	}
	for _, l := range strings.Split(string(raw), "\n") {
		if u, _ := url.Parse(l); u.Port() != "443" {
			t.Fatal("port", l)
		}
	}
	if body := req("GET", base+"device/"+a.ID, nil).Body.String(); strings.Contains(body, "<Телефон>") || !strings.Contains(body, "/s/"+a.Token) {
		t.Fatal("device page")
	}
	req("POST", base+"toggle", url.Values{"id": {a.ID}, "csrf": {csrf}})
	cfg, _ := os.ReadFile(dir + "/xray.json")
	if strings.Contains(string(cfg), a.UUID) || !strings.Contains(string(cfg), b.UUID) {
		t.Fatal("revoke must remove only that key")
	}
	if req("GET", "/s/"+a.Token, nil).Code != 404 || req("GET", "/s/"+b.Token, nil).Code != 200 {
		t.Fatal("subscription after revoke")
	}
	if n := len(links(s.data, a)); n != 3 {
		t.Fatal("links", n)
	}
	hy, _ := os.ReadFile(dir + "/hy2.yaml")
	if strings.Contains(string(hy), a.UUID) || !strings.Contains(string(hy), b.UUID) || !strings.Contains(string(hy), "userpass") {
		t.Fatal("hysteria revoke")
	}
	off := *s.data
	off.Devices = []Device{{ID: "aa", UUID: "u", Disabled: true}}
	if c := string(hy2Config(&off)); !strings.Contains(c, "nobody") || strings.Contains(c, `"aa"`) {
		t.Fatal("hysteria without users")
	}
	before, _ := os.Stat(dir + "/xray.json")
	if w := req("POST", base+"rename", url.Values{"id": {b.ID}, "name": {" Планшет "}, "csrf": {csrf}}); w.Header().Get("Location") != base+"device/"+b.ID {
		t.Fatal("rename redirect")
	}
	req("POST", base+"rename", url.Values{"id": {b.ID}, "name": {"  "}, "csrf": {csrf}})
	now, _ := os.Stat(dir + "/xray.json")
	if saved, _ := load(dir); saved.Devices[1].Name != "Планшет" || saved.Devices[1].UUID != b.UUID || !os.SameFile(before, now) {
		t.Fatal("rename must keep keys and not touch the VPN config")
	}
	set := req("POST", base+"theme", url.Values{"theme": {"ocean"}, "csrf": {csrf}}).Result().Cookies()
	if len(set) != 1 || set[0].Value != "ocean" {
		t.Fatal("theme cookie")
	}
	if len(req("POST", base+"theme", url.Values{"theme": {"x\"><"}, "csrf": {csrf}}).Result().Cookies()) != 0 {
		t.Fatal("unknown theme accepted")
	}
	r := httptest.NewRequest("GET", base, nil)
	r.AddCookie(cookie)
	r.AddCookie(set[0])
	themed := httptest.NewRecorder()
	s.ServeHTTP(themed, r)
	if !strings.Contains(themed.Body.String(), `data-theme="ocean"`) || newMonitor().snapshot().Cores < 1 {
		t.Fatal("theme or cores")
	}
	for path, want := range map[string]string{"": `id="load"`, "protocols": "Сменить ключи", "devices": "Имя нового устройства", "settings": "Скачать настройки"} {
		if p := req("GET", base+path, nil).Body.String(); !strings.Contains(p, want) || !strings.Contains(p, `name="theme"`) || strings.Contains(p, `id="load"`) != (path == "") {
			t.Fatal("tab", path)
		}
	}
	for back, want := range map[string]string{"settings": "settings", "device/" + b.ID: "device/" + b.ID, "//evil.example": "", "device/none": ""} {
		if got := req("POST", base+"theme", url.Values{"theme": {"dark"}, "back": {back}, "csrf": {csrf}}).Header().Get("Location"); got != base+want {
			t.Fatal("back", back, got)
		}
	}
	set1 := func(p, on string) {
		if got := req("POST", base+"protocol", url.Values{"p": {p}, "on": {on}, "csrf": {csrf}}).Header().Get("Location"); got != base+"protocols" {
			t.Fatal("protocol redirect", got)
		}
	}
	titles := func() (s_ []string) {
		for _, l := range links(s.data, b) {
			s_ = append(s_, l.Title)
		}
		return
	}
	xray0, _ := os.Stat(dir + "/xray.json")
	set1("hy2", "0")
	if h, _ := os.ReadFile(dir + "/hy2.yaml"); !strings.HasPrefix(string(h), "# off\n") || strings.Contains(string(h), b.UUID) {
		t.Fatal("hysteria off")
	}
	if x, _ := os.Stat(dir + "/xray.json"); !os.SameFile(xray0, x) {
		t.Fatal("switching Hysteria must not restart Xray")
	}
	set1("vision", "0")
	c := string(serverConfig(s.data))
	if !strings.Contains(c, "fallbacks") || strings.Count(c, b.UUID) != 1 || strings.Join(titles(), ",") != "основной" {
		t.Fatal("vision off", titles())
	}
	set1("xhttp", "0")
	c = string(serverConfig(s.data))
	if strings.Contains(c, "fallbacks") || strings.Contains(c, b.UUID) || strings.Contains(c, `"xhttp"`) || len(titles()) != 0 {
		t.Fatal("xhttp off")
	}
	if p := req("GET", base+"protocols", nil).Body.String(); !strings.Contains(p, "выключен ·") {
		t.Fatal("protocols page")
	}
	set1("bogus", "0")
	if saved, _ := load(dir); len(saved.Off) != 3 {
		t.Fatal("off list", saved.Off)
	}
	for _, p := range []string{"hy2", "vision", "xhttp"} {
		set1(p, "1")
	}
	if now, _ := os.ReadFile(dir + "/xray.json"); string(now) != string(cfg) || len(titles()) != 3 || len(s.data.Off) != 0 {
		t.Fatal("switching back must restore the config")
	}
	pass := func(old, p, again string) string {
		w := req("POST", base+"password", url.Values{"old": {old}, "new": {p}, "again": {again}, "csrf": {csrf}})
		return w.Header().Get("Location")
	}
	s.sessions["other"] = session{"c", time.Now().Add(time.Hour)}
	if pass("bad", "0123456789", "0123456789") != "" || pass("pw", "short", "short") != "" || pass("pw", "0123456789", "012345678x") != "" || !s.data.CheckPassword("pw") {
		t.Fatal("bad password change accepted")
	}
	if pass("pw", "0123456789", "0123456789") != base+"settings?changed" || len(s.sessions) != 1 {
		t.Fatal("password change", s.sessions)
	}
	if saved, _ := load(dir); !saved.CheckPassword("0123456789") {
		t.Fatal("password not saved")
	}
	if !strings.Contains(req("GET", base+"settings?changed", nil).Body.String(), "Пароль изменён") {
		t.Fatal("notice")
	}
	pass("0123456789", "pw-pw-pw-pw", "pw-pw-pw-pw")
	s.data.SetPassword("pw")
	save(dir, s.data)
	os.WriteFile(stub, []byte("#!/bin/sh\necho broken; exit 1\n"), 0o755)
	req("POST", base+"add", url.Values{"name": {"z"}, "csrf": {csrf}})
	after, _ := os.ReadFile(dir + "/xray.json")
	if len(s.data.Devices) != 2 || string(after) != string(cfg) {
		t.Fatal("rejected config must not be applied")
	}
	if got, err := load(dir); err != nil || len(got.Devices) != 2 {
		t.Fatal("reload", err)
	}
	for i := 0; i < 5; i++ {
		req("POST", base+"login", url.Values{"password": {"bad"}})
	}
	if !strings.Contains(req("POST", base+"login", url.Values{"password": {"pw"}}).Body.String(), "Слишком много") {
		t.Fatal("no throttle")
	}
}

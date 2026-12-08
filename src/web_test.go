package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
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
	if !strings.Contains(req("GET", base+"stats", nil).Body.String(), `"series":{}`) {
		t.Fatal("stats")
	}
	if !strings.Contains(req("GET", base+"online", nil).Body.String(), `"total":0`) {
		t.Fatal("online")
	}
	body := req("GET", base+"users", nil).Body.String()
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
	if body := req("GET", base+"user/"+a.ID, nil).Body.String(); strings.Contains(body, "<Телефон>") || !strings.Contains(body, "/s/"+a.Token) {
		t.Fatal("user page")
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
	if w := req("POST", base+"rename", url.Values{"id": {b.ID}, "name": {" Планшет "}, "csrf": {csrf}}); w.Header().Get("Location") != base+"user/"+b.ID {
		t.Fatal("rename redirect")
	}
	req("POST", base+"rename", url.Values{"id": {b.ID}, "name": {"  "}, "csrf": {csrf}})
	now, _ := os.Stat(dir + "/xray.json")
	if saved, _ := load(dir); saved.Devices[1].Name != "Планшет" || saved.Devices[1].UUID != b.UUID || !os.SameFile(before, now) {
		t.Fatal("rename must keep keys and not touch the VPN config")
	}
	set := req("POST", base+"theme", url.Values{"theme": {"dark"}, "csrf": {csrf}}).Result().Cookies()
	if len(set) != 1 || set[0].Value != "dark" {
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
	if !strings.Contains(themed.Body.String(), `data-theme="dark"`) || newMonitor().snapshot(nil).Cores < 1 {
		t.Fatal("theme or cores")
	}
	for path, want := range map[string]string{"": `id="load"`, "protocols": "Сменить ключи", "users": "Имя нового пользователя", "site": "Опубликовать", "settings": "Скачать настройки"} {
		if p := req("GET", base+path, nil).Body.String(); !strings.Contains(p, want) || !strings.Contains(p, `name="theme"`) || strings.Contains(p, `id="load"`) != (path == "") {
			t.Fatal("tab", path)
		}
	}
	for back, want := range map[string]string{"settings": "settings", "user/" + b.ID: "user/" + b.ID, "//evil.example": "", "user/none": ""} {
		if got := req("POST", base+"theme", url.Values{"theme": {"light"}, "back": {back}, "csrf": {csrf}}).Header().Get("Location"); got != base+want {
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
	if !strings.Contains(c, "fallbacks") || strings.Count(c, b.UUID) != 1 || strings.Join(titles(), ",") != "VLESS XHTTP" {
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
	taskDir = t.TempDir()
	siteDir, libSite, certAddr = t.TempDir(), t.TempDir(), "127.0.0.1:1"
	os.WriteFile(libSite+"/index.html", []byte("stock"), 0o644)
	post := func(path string, kv ...string) string {
		v := url.Values{"csrf": {csrf}}
		for i := 0; i < len(kv); i += 2 {
			v.Set(kv[i], kv[i+1])
		}
		return req("POST", base+path, v).Body.String()
	}
	queued := func() string {
		b, _ := os.ReadFile(dir + "/task")
		os.Remove(dir + "/task")
		return string(b)
	}
	post("hysteria", "port", "8443", "hop", "20000-30000", "obfs", "yes", "up", "100", "down", "50")
	hyc, _ := os.ReadFile(dir + "/hy2.yaml")
	hl := hy2Link(s.data, b)
	if queued() != "net\n" || !strings.Contains(string(hyc), `":8443"`) || !strings.Contains(string(hyc), "salamander") || !strings.Contains(string(hyc), "100 mbps") ||
		!strings.Contains(hl, ":8443/") || !strings.Contains(hl, "obfs=salamander") || !strings.Contains(hl, "mport=20000-30000") {
		t.Fatal("hysteria settings", hl)
	}
	for _, bad := range [][]string{{"port", "22"}, {"hop", "30000-20000"}, {"hop", "1;reboot"}, {"up", "x"}} {
		if !strings.Contains(post("hysteria", bad...), "Не применено") || s.data.HyPort() != 8443 {
			t.Fatal("bad hysteria setting accepted", bad)
		}
	}
	post("hysteria", "port", "443")
	if s.data.HyPortSet != 0 || s.data.HyObfs != "" || queued() != "net\n" {
		t.Fatal("hysteria defaults")
	}
	old := s.data.XHTTPPath
	post("xhttp", "path", "/api/v2", "mode", "packet-up", "mux", "4")
	if l := links(s.data, b)[0].URL; !strings.Contains(l, "mode=packet-up") || !strings.Contains(l, "path=%2Fapi%2Fv2") || !strings.Contains(l, "maxConnections%22%3A4") {
		t.Fatal("xhttp", l)
	}
	for _, bad := range [][]string{{"path", "x", "mode", "auto", "mux", "2"}, {"path", "/abc", "mode", "zzz", "mux", "2"}, {"path", "/abc", "mode", "auto", "mux", "99"}} {
		if !strings.Contains(post("xhttp", bad...), "Не применено") || s.data.XHTTPPath != "/api/v2" {
			t.Fatal("bad xhttp accepted", bad)
		}
	}
	post("xhttp", "path", old, "mode", "stream-one", "mux", "2")
	s.data.XMode, s.data.XMux = "", 0
	render(dir, s.data)
	save(dir, s.data)
	cfg, _ = os.ReadFile(dir + "/xray.json")
	for _, bad := range [][2]string{{"a.example.org;id", "b.example.org"}, {"example.org", "b.example.org"}} {
		post("telegram", "do", "on", "web", bad[0], "tls", bad[1], "sure", "yes")
		if queued() != "" {
			t.Fatal("bad domain queued", bad)
		}
	}
	post("telegram", "do", "on", "web", "w.example.org", "tls", "t.example.org", "sure", "yes")
	if queued() != "telegram on w.example.org t.example.org\n" {
		t.Fatal("telegram task")
	}
	os.WriteFile(taskDir+"/result", []byte("running telegram\n"), 0o600)
	if !strings.Contains(post("restartweb"), "ещё выполняется") || queued() != "" {
		t.Fatal("one task at a time")
	}
	if !strings.Contains(req("GET", base+"protocols", nil).Body.String(), "выполняется") {
		t.Fatal("task card")
	}
	os.Remove(taskDir + "/result")
	post("sitebuild", "template", "guide", "name", "N", "tagline", "T", "entries", "A\nb", "sure", "yes")
	if i, _ := os.ReadFile(siteDir + "/index.html"); !strings.Contains(string(i), "<h1>T</h1>") {
		t.Fatal("site build", string(i))
	}
	upload := func(c *http.Cookie, size int) int {
		zr, n := zipOf(t, "index.html", "style.css")
		raw := make([]byte, n)
		zr.Read(raw)
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		mw.WriteField("csrf", csrf)
		mw.WriteField("sure", "yes")
		fw, _ := mw.CreateFormFile("zip", "s.zip")
		fw.Write(raw)
		fw.Write(make([]byte, size))
		mw.Close()
		r := httptest.NewRequest("POST", base+"siteupload", &body)
		r.Header.Set("Content-Type", mw.FormDataContentType())
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Code
	}
	upload(nil, 0)
	if i, _ := os.ReadFile(siteDir + "/index.html"); string(i) == "x" {
		t.Fatal("anonymous upload")
	}
	if upload(cookie, 22<<20) != http.StatusRequestEntityTooLarge || upload(cookie, 0) != http.StatusSeeOther {
		t.Fatal("upload")
	}
	if i, _ := os.ReadFile(siteDir + "/index.html"); string(i) != "x" {
		t.Fatal("upload not applied", string(i))
	}
	post("siterestore", "from", "default", "sure", "yes")
	if i, _ := os.ReadFile(siteDir + "/index.html"); string(i) != "stock" {
		t.Fatal("restore", string(i))
	}
	post("awginstall", "sure", "yes", "version", "2.0")
	if s.data.AWG.Version != "2.0" {
		t.Fatal("awg version at install")
	}
	queued()
	post("awginstall", "sure", "yes")
	if s.data.AWG == nil || s.data.AWG.Version != "3.1" || queued() != "awg install\n" || s.data.Devices[0].Num == 0 {
		t.Fatal("awg install")
	}
	if strings.Contains(req("GET", base+"user/"+b.ID, nil).Body.String(), "HeaderProtectionKey") {
		t.Fatal("config before the module is installed")
	}
	os.WriteFile(taskDir+"/awg-ready", nil, 0o600)
	if p := req("GET", base+"user/"+b.ID, nil).Body.String(); !strings.Contains(p, "HeaderProtectionKey") {
		t.Fatal("device config")
	}
	if w := req("GET", base+"awgconf/"+b.ID, nil); !strings.HasPrefix(w.Body.String(), "[Interface]") || !strings.Contains(w.Header().Get("Content-Disposition"), ".conf") {
		t.Fatal("download")
	}
	post("awg", "version", "2.0", "port", "40123", "mtu", "1300", "dns", "9.9.9.9", "i1", "")
	if s.data.AWG.Version != "2.0" || s.data.AWG.Port != 40123 || s.data.AWG.H[0] == "1" || queued() != "net\n" {
		t.Fatal("awg settings", s.data.AWG)
	}
	for _, bad := range [][]string{{"version", "2.0", "port", "443", "mtu", "1300", "dns", "9.9.9.9"}, {"version", "2.0", "port", "40123", "mtu", "1300", "dns", "x"},
		{"version", "2.0", "port", "40123", "mtu", "1300", "dns", "9.9.9.9", "i1", "<b 0x00>\nPostUp = id"}} {
		if !strings.Contains(post("awg", bad...), "Не применено") || s.data.AWG.Port != 40123 || s.data.AWG.I1 != "" {
			t.Fatal("bad awg accepted", bad)
		}
	}
	post("protocol", "p", "awg", "on", "0")
	if string(awgServerConfig(s.data)) != "# off\n" || queued() != "net\n" {
		t.Fatal("awg off")
	}
	os.Remove(taskDir + "/awg-ready")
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

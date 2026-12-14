package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A request whose body never arrives must not hold up anybody else, with or
// without the panel path, signed in or not.
func TestSlowBodyDoesNotBlock(t *testing.T) {
	d := NewData("vpn.example.com", "pw")
	d.Devices = []Device{{ID: "aa", Name: "a", UUID: newUUID(), Token: "ab12"}}
	dir := t.TempDir()
	s := &server{dir: dir, data: d, sessions: map[string]session{}, traffic: newTraffic(dir)}
	h := httptest.NewServer(s)
	defer h.Close()
	c := &http.Client{Timeout: 3 * time.Second}
	for _, request := range []string{"POST /" + d.PanelPath + "/login", "GET /" + d.PanelPath + "/", "POST /nothing", "GET /s/unknown"} {
		conn, err := net.Dial("tcp", h.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(conn, "%s HTTP/1.1\r\nHost: x\r\nContent-Type: application/x-www-form-urlencoded\r\nContent-Length: 100\r\n\r\n", request)
		time.Sleep(200 * time.Millisecond)
		r, err := c.Get(h.URL + "/s/ab12")
		conn.Close()
		if err != nil {
			t.Fatal("held up by ", request[:4], err)
		}
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
	}
}

// What the helper leaves behind when it is killed does not block the buttons.
func TestDeadTaskIsNotRunning(t *testing.T) {
	old := taskDir
	taskDir = t.TempDir()
	defer func() { taskDir = old }()
	result := taskDir + "/result"
	writeAtomic(result, []byte("running maintain modules\n"), 0o600)
	if !readTask().Running() || request(t.TempDir(), "maintain", "restart") == nil {
		t.Fatal("a fresh task must count as running")
	}
	past := time.Now().Add(-taskLimit - time.Minute)
	os.Chtimes(result, past, past)
	if x := readTask(); x.State != "error" {
		t.Fatal("state", x.State)
	}
	if err := request(t.TempDir(), "maintain", "restart"); err != nil {
		t.Fatal(err)
	}
}

func TestLogHidesAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"from 203.0.113.7:51234 rejected":         "from <IP>:51234 rejected",
		"from tcp:[2001:db8::1]:443 failed":       "from tcp:[<IP>]:443 failed",
		"from tcp:2001:db8:0:1:2:3:4:5: closed":   "from tcp:<IP>: closed",
		"read udp 198.51.100.2:1->192.0.2.9:53.":  "read udp <IP>:1-><IP>:53.",
		"dial 2001:db8::7.":                       "dial <IP>.",
		"listen 127.0.0.1:10085 and [::1]:2096":   "listen 127.0.0.1:10085 and [::1]:2096",
		"2026/12/13 12:34:56.123 Xray 26.11.9 ok": "2026/12/13 12:34:56.123 Xray 26.11.9 ok",
	} {
		if got := hideIPs(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Every button that opens a popup has its popup on the same page.
func TestEveryPopupExists(t *testing.T) {
	d := NewData("vpn.example.com", "pw")
	d.Devices = []Device{{ID: "aa", Name: "a", UUID: newUUID(), Token: "ab12"}}
	dir := t.TempDir()
	s := &server{dir: dir, data: d, sessions: map[string]session{sid("c"): {csrf: "t", expires: time.Now().Add(time.Hour)}}, mon: newMonitor(), traffic: newTraffic(dir), clients: newRegistry(dir)}
	old := taskDir
	taskDir = t.TempDir()
	defer func() { taskDir = old }()
	target := regexp.MustCompile(`popovertarget="([^"]+)"`)
	pages := []string{"", "protocols", "users", "users?id=aa"}
	for tab, parts := range map[string][]tabInfo{"site": siteParts, "settings": settingsParts} {
		for _, p := range parts {
			pages = append(pages, tab+"?part="+p.ID)
		}
	}
	for _, page := range pages {
		r := httptest.NewRequest("GET", s.base()+page, nil)
		r.AddCookie(&http.Cookie{Name: "s", Value: "c"})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		for _, m := range target.FindAllStringSubmatch(w.Body.String(), -1) {
			if !strings.Contains(w.Body.String(), `id="`+m[1]+`"`) {
				t.Error(page, "has no popup", m[1])
			}
		}
	}
}

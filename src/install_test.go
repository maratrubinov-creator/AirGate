package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// What to install: Enter takes the default, an unclear answer is asked again.
func TestAskYes(t *testing.T) {
	cmd := exec.Command("bash", "-c", `set -euo pipefail
. ../lib.sh
ASK_PIPE=1
ask_yes A a yes; ask_yes B b no; ask_yes C c yes; ask_yes D d no
E=no; ask_yes E e yes
echo "=$A $B $C $D $E="`)
	cmd.Stdin = strings.NewReader("\n\nн\nчто\nда\n")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "=yes no no yes no=") {
		t.Fatalf("%v: %s", err, out)
	}
}

// The questions of install.sh: a wrong answer is asked again.
func TestAskDomain(t *testing.T) {
	bash := func(answers string) string {
		cmd := exec.Command("bash", "-c", `set -euo pipefail
. ../lib.sh
getent() { case "$2" in vpn.example.com|web.example.com) echo "192.0.2.1 x" ;; other.example.com) echo "192.0.2.2 x" ;; *) return 2 ;; esac; }
ask_domain WEB web 192.0.2.1 optional vpn.example.com
echo "=$WEB="`)
		cmd.Stdin = strings.NewReader(answers)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	out := bash("bad\nvpn.example.com\nnone.example.com\nother.example.com\nHTTPS://Web.example.com/\n")
	for _, want := range []string{"не похоже", "разные имена", "не найден", "а нужен 192.0.2.1", "=web.example.com="} {
		if !strings.Contains(out, want) {
			t.Fatalf("no %q in %q", want, out)
		}
	}
	t.Setenv("UI_LANG", "en")
	if out := bash("bad\n\n"); !strings.Contains(out, "does not look like") {
		t.Fatalf("english: %q", out)
	}
	if out := bash("\n"); !strings.Contains(out, "==") {
		t.Fatalf("skipping: %q", out)
	}
}

// A skipped Hysteria is offered for installation, through the root helper.
func TestHysteriaButton(t *testing.T) {
	oldCert, oldTask := certDir, taskDir
	defer func() { certDir, taskDir = oldCert, oldTask }()
	certDir, taskDir = t.TempDir(), t.TempDir()
	stub := certDir + "/xray"
	os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	t.Setenv("XRAY_BIN", stub)
	s := &server{dir: t.TempDir(), data: NewData("vpn.example.org", "pw"), sessions: map[string]session{sid("x"): {"c", time.Now().Add(time.Hour)}}, mon: newMonitor()}
	s.traffic, s.clients = newTraffic(s.dir), newRegistry(s.dir)
	do := func(method, path, body string) string {
		r := httptest.NewRequest(method, s.base()+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: "s", Value: "x"})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Body.String()
	}
	if !strings.Contains(do("GET", "protocols", ""), "Установить Hysteria 2") {
		t.Fatal("no button")
	}
	do("POST", "hyinstall", "csrf=c&sure=yes")
	if b, _ := os.ReadFile(filepath.Join(s.dir, "task")); string(b) != "hysteria install\n" {
		t.Fatalf("task %q", b)
	}
}

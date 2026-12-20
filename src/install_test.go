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
ask_yes A a yes; ask_yes B b no; ask_yes C c yes; ask_yes D d no; ask_yes F f no
E=no; ask_yes E e yes
echo "=$A $B $C $D $E $F="`)
	cmd.Stdin = strings.NewReader("\n\nn\nд\nда\nY\nNo\n")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "=yes no no yes no no=") || strings.Count(string(out), "yes or no") == 0 && strings.Count(string(out), "yes или no") != 2 {
		t.Fatalf("%v: %s", err, out)
	}
}

// The end of install.sh: only a clean run wipes the screen with its scrollback,
// and the address comes before the password.
func TestFinalScreen(t *testing.T) {
	show := func(warn, password string) string {
		out, err := exec.Command("bash", "-c", `set -euo pipefail
. ../lib.sh
export TERM=xterm-256color; TTY_OUT=1; HY2_STATE=a; AWG_STATE=b; TG_STATE=c; WARN=(`+warn+`)
final_screen https://vpn.example.com/x/ '`+password+`'`).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	const wipe = "\x1b[H\x1b[2J\x1b[3J"
	good := show("", "secret-demo")
	address, password := strings.Index(good, "https://vpn.example.com/x/"), strings.Index(good, "secret-demo")
	if !strings.HasPrefix(good, wipe) || address < 0 || password < address {
		t.Fatalf("%q", good)
	}
	if bad := show("oops", ""); strings.Contains(bad, wipe) || !strings.Contains(bad, "oops") || !strings.Contains(bad, "прежний") {
		t.Fatalf("%q", bad)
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
	// Right away, before the helper has spoken, the row shows the installation.
	if page := do("GET", "protocols", ""); !strings.Contains(page, "data-job=") || strings.Contains(page, `id="job"`) {
		t.Fatal("no progress in the row")
	}
	os.WriteFile(filepath.Join(taskDir, "result"), []byte("running hysteria\n"), 0o600)
	log := "== Скачиваю Hysteria\n" + strings.Repeat("x\n", 40) + "Hysteria: 9.0 из 18.0 МБ (50 %)\n"
	os.WriteFile(filepath.Join(taskDir, "log"), []byte(log), 0o600)
	if got := do("GET", "task", ""); !strings.Contains(got, `"step":"Скачиваю Hysteria"`) || !strings.Contains(got, `"percent":50`) {
		t.Fatal(got)
	}
	os.WriteFile(filepath.Join(taskDir, "result"), []byte("error hysteria\n"), 0o600)
	if page := do("GET", "protocols", ""); !strings.Contains(page, "Не удалось: Скачиваю Hysteria") {
		t.Fatal("no failure in the row")
	}
}

// The download shows how far it is and passes on a failure.
func TestFetchShow(t *testing.T) {
	out, err := exec.Command("bash", "-c", `set -euo pipefail
. ../lib.sh
curl() { case "$1" in -fsSLI) printf 'Content-Length: 2097152\r\n' ;; *) head -c 2097152 /dev/zero >"${@: -2:1}" ;; esac; }
fetch_show http://x "$1" file
curl() { return 22; }
fetch_show http://x "$1.2" other || echo failed`, "_", t.TempDir()+"/f").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "file: 2.0 из 2.0 МБ (100 %)") || !strings.Contains(string(out), "failed") {
		t.Fatalf("%v: %s", err, out)
	}
}

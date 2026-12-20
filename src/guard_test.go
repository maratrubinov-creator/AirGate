package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A dropped connection lets the work finish; Ctrl-C and a stopped service roll
// it back. In both cases the journal keeps the output.
func TestGuard(t *testing.T) {
	for signal, want := range map[string]string{"HUP": "finished", "PIPE": "finished", "INT": "rolled back", "TERM": "rolled back"} {
		log := filepath.Join(t.TempDir(), "log")
		cmd := exec.Command("bash", "-c", `set -Eeuo pipefail
. ../lib.sh
back() { trap - ERR; trap '' INT TERM; echo "rolled back"; exit 1; }
guard back "$1"
kill -$2 $$
echo finished
unguard`, "_", log, signal)
		// Its output is closed, as after a lost terminal.
		err := cmd.Run()
		b, _ := os.ReadFile(log)
		for i := 0; i < 100 && !strings.Contains(string(b), want); i++ {
			exec.Command("sleep", "0.05").Run()
			b, _ = os.ReadFile(log)
		}
		if strings.TrimSpace(string(b)) != want || (err == nil) != (want == "finished") {
			t.Errorf("%s: %q, %v", signal, b, err)
		}
	}
}

func TestNginxIsRestarted(t *testing.T) {
	dir := t.TempDir()
	out, err := exec.Command("bash", "-c", `set -euo pipefail
. ../lib.sh
systemctl() { echo "$*"; }
keep_nginx_running "$1"`, "_", dir).CombinedOutput()
	b, _ := os.ReadFile(filepath.Join(dir, "nginx.service.d", "vpnpanel.conf"))
	if err != nil || !strings.Contains(string(out), "daemon-reload") || !strings.Contains(string(b), "Restart=on-failure") {
		t.Fatalf("%v: %s %s", err, out, b)
	}
}

// The rollback puts back helpers, services and Hysteria as they were.
func TestSystemFilesComeBack(t *testing.T) {
	root, backup := t.TempDir(), t.TempDir()
	files := []string{"etc/systemd/system/vpnpanel-hy2.service", "usr/local/sbin/vpnpanel-task", "usr/local/sbin/airgate-uninstall",
		"usr/local/lib/vpnpanel/lib.sh", "usr/local/bin/hysteria"}
	put := func(name, text string) {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range files {
		put(f, "old")
	}
	run := func(what string) {
		out, err := exec.Command("bash", "-c", `set -euo pipefail
. ../lib.sh
`+what+` "$1" "$2"`, "_", backup, root).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v %s", what, err, out)
		}
	}
	run("save_system")
	for _, f := range files {
		put(f, "new")
	}
	run("restore_system")
	for _, f := range files {
		if b, _ := os.ReadFile(filepath.Join(root, f)); string(b) != "old" {
			t.Error(f, "was not brought back:", string(b))
		}
	}
}

// An installation that stops late still shows the new password, once.
func TestUnfinishedInstallShowsPassword(t *testing.T) {
	for output, shown := range map[string]bool{"Пароль: abc\nАдрес панели: x": true, "": false, "Настройки восстановлены": false} {
		out, err := exec.Command("bash", "-c", `set -euo pipefail
. ../lib.sh
INIT="$1"
trap 'show_unfinished "${INIT:-}"' EXIT
false`, "_", output).Output()
		if err == nil || (output != "" && strings.Contains(string(out), output)) != shown {
			t.Errorf("%q: %v %q", output, err, out)
		}
	}
}

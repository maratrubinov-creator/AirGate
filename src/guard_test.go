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

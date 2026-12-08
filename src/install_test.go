package main

import (
	"os/exec"
	"strings"
	"testing"
)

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

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDamagedSettings(t *testing.T) {
	dir := t.TempDir()
	d := NewData("vpn.example.com", "pw")
	if err := save(dir, d); err != nil {
		t.Fatal(err)
	}
	first := d.Fingerprint
	d.Fingerprint = "chrome"
	if err := save(dir, d); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "data.json")
	if got, err := load(dir); err != nil || got.Fingerprint != "chrome" {
		t.Fatal(got, err)
	}
	os.WriteFile(file, nil, 0o600) // what a power cut can leave
	if got, err := load(dir); err != nil || got.Fingerprint != first {
		t.Fatal(got, err)
	}
	// Saving over the damaged file keeps the good copy.
	if err := save(dir, d); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file + ".prev")
	if !strings.Contains(string(b), `"`+first+`"`) {
		t.Fatal("copy lost")
	}
	if st, err := os.Stat(file + ".prev"); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatal("mode", err)
	}
	os.WriteFile(file, nil, 0o600)
	os.Remove(file + ".prev")
	if _, err := load(dir); err == nil {
		t.Fatal("empty settings accepted")
	}
}

func TestRestoreAndPrune(t *testing.T) {
	dir := t.TempDir()
	script := `set -eu
. ../lib.sh
cd "$1"
mkdir backup data root
echo old >backup/data.json; echo old >backup/xray.json
echo keep >victim
ln -s ../victim data/data.json
restore_data backup data
[ "$(cat victim)" = keep ]
[ ! -L data/data.json ] && [ "$(cat data/data.json)" = old ]
for n in 20261201-000000 20261202-000000 20261203-000000 20261204-000000 20261205-000000; do mkdir root/vpnpanel-backup-$n; done
mkdir root/vpnpanel-backup-mine; touch root/vpnpanel-backup.json
for n in 1 2 3 4; do mkdir root/vpnpanel-web-2026120$n-000000 root/vpnpanel-sites-2026120$n-000000; done
prune_backups root
ls root | tr '\n' ' '`
	out, err := exec.Command("bash", "-c", script, "test", dir).CombinedOutput()
	want := "vpnpanel-backup-20261203-000000 vpnpanel-backup-20261204-000000 vpnpanel-backup-20261205-000000 vpnpanel-backup-mine vpnpanel-backup.json " +
		"vpnpanel-web-20261202-000000 vpnpanel-web-20261203-000000 vpnpanel-web-20261204-000000 " +
		"vpnpanel-sites-20261202-000000 vpnpanel-sites-20261203-000000 vpnpanel-sites-20261204-000000"
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !sameSet(strings.Fields(string(out)), strings.Fields(want)) {
		t.Fatalf("%s", out)
	}
}

func sameSet(a, b []string) bool {
	seen := map[string]bool{}
	for _, x := range a {
		seen[x] = true
	}
	for _, x := range b {
		if !seen[x] {
			return false
		}
	}
	return len(a) == len(b)
}

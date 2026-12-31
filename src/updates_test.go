package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	for out, want := range map[string]string{
		"Xray 26.11.9 (Xray, Penetrates Everything.) 1a2b (go1.26.0 linux/amd64)": "26.11.9",
		"  ░█▀▀ 1.2\n\nVersion:\tv2.14.0\nBuildDate: 2026.1.1\n":                  "2.14.0",
		"telemt 3.5.16": "3.5.16", "nginx version: nginx/1.24.0 (Ubuntu)": "1.24.0", "certbot 2.9.0": "2.9.0", "no": "",
	} {
		if got := versionIn(out); got != want {
			t.Fatal(out, got)
		}
	}
	if !newer("26.12.1", "26.11.9") || !newer("2.15", "2.14.9") || newer("2.14.0", "2.14.0") || newer("26.3.27", "26.11.9") {
		t.Fatal("newer")
	}
	if c := (component{"Caddy", "2.6.2-6ubuntu0.1", "2.6.2-6ubuntu0.2", "system"}); !c.New() || c.Shown() != "2.6.2" || c.Next() != "исправления" {
		t.Fatal("package revision")
	}
	old, oldDir := asked, taskDir
	defer func() { asked, taskDir = old, oldDir }()
	asked = func(name, _ string) string {
		if strings.Contains(name, "telemt") {
			return ""
		}
		return "2.0.0"
	}
	taskDir = t.TempDir()
	d := NewData("vpn.example.com", "pw")
	if v := d.versions(); v.Modules || v.System || v.Panel || v.Checked != "" || len(v.List) != 5 {
		t.Fatalf("%+v", v)
	}
	os.WriteFile(taskDir+"/versions", []byte("checked 1796729000\nxray 2.1.0\nhysteria -\nnginx 1.28.0-1 1.28.0-1\ncertbot 2.9.0-1 2.9.0-1\npanel 999.0\n"), 0o600)
	v := d.versions()
	if !v.Modules || v.System || !v.Panel || v.Checked == "" || v.List[1].New() {
		t.Fatalf("%+v", v)
	}
	os.WriteFile(taskDir+"/versions", []byte("checked 1796729000\nxray 2.0.0\nhysteria 2.0.0\nnginx 1.28.0-1 1.28.0-1\ncertbot 2.9.0-1 2.9.0-2\npanel "+release+"\n"), 0o600)
	if v = d.versions(); v.Modules || !v.System || v.Panel {
		t.Fatalf("certbot update not detected: %+v", v)
	}
}

func TestReleaseMatchesChangelog(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Skip(err)
	}
	out, _ := exec.Command("bash", "-c", `. ../maintain.sh; SRC=..; repo_release`).Output()
	if got := strings.TrimSpace(string(out)); got != release || !strings.Contains(string(b), "## "+release+"\n") {
		t.Fatal("release", got)
	}
	// Panels up to beta 29 look for this line, hidden in a comment, to see an update.
	if !strings.Contains(string(b), "\n## Бета 30\n") {
		t.Fatal("old updaters would not see the new version")
	}
}

func TestPause(t *testing.T) {
	d := NewData("vpn.example.com", "pw")
	d.Devices = []Device{{ID: "a", Name: "a", UUID: newUUID(), Token: randHex(16)}}
	d.Paused = true
	if d.On("xhttp") || !d.Enabled("xhttp") || d.Has(d.Devices[0], "vision") || d.Has(d.Devices[0], "hy2") {
		t.Fatal("paused")
	}
	// The front inbound stays: the panel is behind it.
	c := string(serverConfig(d))
	if !strings.Contains(c, `"tag": "vision"`) || strings.Contains(c, d.Devices[0].UUID) || !strings.Contains(c, "realitySettings") {
		t.Fatal(c)
	}
}

func TestMaintainTestXray(t *testing.T) {
	dir := t.TempDir()
	cfg := `{"log":{"loglevel":"warning","access":"none","error":"/var/log/vpnpanel/xray-error.log"},"inbounds":[]}`
	if err := os.WriteFile(dir+"/xray.json", []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	okStub := `#!/bin/sh
set -eu
[ "$*" = "run -test -c stdin:" ]
[ "$XRAY_LOCATION_ASSET" = "/test/asset" ]
python3 -c 'import json, sys; c = json.load(sys.stdin); assert c["log"] == {"loglevel": "warning"}, c["log"]'
`
	if err := os.WriteFile(dir+"/xray-ok", []byte(okStub), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("bash", "-c", `. ../maintain.sh; DATA="$1"; ASSET="$2"; test_xray "$3"`, "_", dir, "/test/asset", dir+"/xray-ok").CombinedOutput()
	if err != nil {
		t.Fatalf("expected ok, got %v: %s", err, out)
	}
	badStub := `#!/bin/sh
echo "Xray 26.12.22 (Xray, Penetrates Everything.)"
echo "A unified platform for anti-censorship."
echo "2026/12/26 15:00:00 [Info] Reading config"
echo "2026/12/26 15:00:00 [Warning] deprecated"
echo "Failed to start: bad config"
exit 23
`
	if err := os.WriteFile(dir+"/xray-bad", []byte(badStub), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err = exec.Command("bash", "-c", `. ../maintain.sh; DATA="$1"; ASSET="$2"; test_xray "$3"`, "_", dir, "/test/asset", dir+"/xray-bad").CombinedOutput()
	got := string(out)
	if err == nil || !strings.Contains(got, "Failed to start: bad config") || strings.Contains(got, "[Info]") || strings.Contains(got, "[Warning]") {
		t.Fatalf("expected filtered error, got %v: %q", err, got)
	}
}

func TestMaintainCheckTelemt(t *testing.T) {
	dir := t.TempDir()
	put := func(name, body string) {
		if err := os.WriteFile(dir+"/"+name, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put("ss", "#!/bin/sh\necho 'LISTEN 127.0.0.1:18080'\n")
	put("systemctl", "#!/bin/sh\n[ \"$1\" = is-active ]\n")
	put("curl", "#!/bin/sh\ncase \"$*\" in *https://web.example.com/*) exit 0 ;; *) exit 1 ;; esac\n")
	out, err := exec.Command("bash", "-c", `PATH="$1:$PATH"; . ../maintain.sh; panel() { echo "web.example.com - 192.0.2.1"; }; check_telemt`, "_", dir).CombinedOutput()
	if err != nil {
		t.Fatalf("expected ok, got %v: %s", err, out)
	}
	put("ss", "#!/bin/sh\nexit 0\n")
	put("systemctl", "#!/bin/sh\n[ \"$1\" = is-failed ]\n")
	if out, err = exec.Command("bash", "-c", `PATH="$1:$PATH"; . ../maintain.sh; check_telemt`, "_", dir).CombinedOutput(); err == nil {
		t.Fatalf("expected failure when telemt failed: %s", out)
	}
}

func TestUpdateIndicator(t *testing.T) {
	old := taskDir
	taskDir = t.TempDir()
	defer func() { taskDir = old }()
	check := func(data string, want bool) {
		t.Helper()
		if err := os.WriteFile(taskDir+"/versions", []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if readVersions().available() != want {
			t.Errorf("unexpected indicator for %q", data)
		}
	}
	check("panel "+release, false)
	check("panel 999.0.0", true)
	check("panel 999.0.0/bad", false)
	check("panel -\nnote panel 999.0.0", false)
	check("xray 3.0 2.0", true)
	check("telemt 3.0 3.0", false)
	check("hysteria 3.0", false)
	check("nginx 1.0-1 1.0-2", true)
	check("certbot - 2.0", false)
}

func TestUpdateNotes(t *testing.T) {
	out, err := exec.Command("bash", "-c", `. ../maintain.sh
installed() { echo 1.0.0; }
printf 'xray 2.0.0\n' | module_snapshot
printf '## 2.0.0\n- Test\n\npanel 999.0\n## 1.0.0\n- Old\n' | release_notes 2.0.0 | module_snapshot`).CombinedOutput()
	if err != nil || string(out) != "xray 2.0.0 1.0.0\nnote - Test\nnote panel 999.0\n" {
		t.Fatalf("release notes: %v %q", err, out)
	}
}

func TestCheckSnapshot(t *testing.T) {
	cmd := exec.Command("bash", "-c", `. ../maintain.sh
OUT="$1"
SRC="$OUT/source"
BIN="$OUT/bin"
MODULES=xray
mkdir "$BIN"
touch "$BIN/xray"
chmod +x "$BIN/xray"
timeout() { shift; "$@"; }
apt-get() { :; }
packages() { :; }
latest() { echo 3.0.0; }
installed() { echo 2.0.0; }
fetch_panel() { mkdir "$SRC"; printf '## 9.0.0\n- News\n## 8.0.0\n- Old\n' >"$SRC/CHANGELOG.md"; }
publish() { mv "$1" "$OUT/$2"; }
do_check
cat "$OUT/versions"`, "_", t.TempDir())
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "xray 3.0.0 2.0.0\npanel 9.0.0\nnote - News\n") || strings.Contains(string(out), "Old") {
		t.Fatalf("snapshot: %v %q", err, out)
	}
}

func TestVersionSnapshot(t *testing.T) {
	old := taskDir
	taskDir = t.TempDir()
	defer func() { taskDir = old }()
	path := taskDir + "/versions"
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, "panel 999.0\nnote first\n")
	first := readVersions()
	if !first.available() || len(first.notes) != 1 {
		t.Fatal("missing initial version")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	write(path+".new", "panel 0.0.0\nnote other\n")
	if err := os.Chtimes(path+".new", info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
	next := readVersions()
	if next.available() || len(next.notes) != 1 || next.notes[0] != "other" || first.notes[0] != "first" {
		t.Fatal("stale or mutated snapshot")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if readVersions().panel() != "" {
		t.Fatal("missing file returned cached data")
	}
}

func TestSelectedUpdates(t *testing.T) {
	old := taskDir
	taskDir = t.TempDir()
	defer func() { taskDir = old }()
	v := versions{List: []component{
		{"Xray", "1", "2", "modules"},
		{"Hysteria 2", "1", "1", "modules"},
		{"telemt", "1", "2", "modules"},
		{"nginx", "1", "2", "system"},
		{"certbot", "1", "", "system"},
		{"Панель", "1", "2", "panel"},
	}}
	if v.AllAction() != "all-xray-telemt-nginx-panel" || (versions{}).AllAction() != "" {
		t.Fatal("wrong selection")
	}
	for _, action := range []string{"xray", "hysteria", "telemt", "nginx", "certbot", "panel", v.AllAction(), "all-panel"} {
		s := &server{dir: t.TempDir()}
		if s.maintain(action, "") == nil || s.maintain(action, "yes") != nil {
			t.Fatal("confirmation", action)
		}
		b, err := os.ReadFile(s.dir + "/task")
		if err != nil || string(b) != "maintain "+action+"\n" {
			t.Fatal("request", action)
		}
	}
	for _, bad := range []string{"all", "all-", "all-unknown", "all-panel-xray", "all-nginx-nginx", "xray telemt", "all-restart"} {
		if (&server{dir: t.TempDir()}).maintain(bad, "yes") == nil {
			t.Fatal("unexpected action", bad)
		}
	}
}

func TestUpdateDispatch(t *testing.T) {
	const script = `. ../maintain.sh
BIN="$2"; OUT="$2"
touch "$BIN"/{xray,hysteria,telemt}
chmod +x "$BIN"/{xray,hysteria,telemt}
installed() { echo 1; }
latest() { echo 2; }
update_module() { echo "selected $1"; [ "$1" != "$fail" ]; }
apt-get() { if [ "$1" = install ]; then echo "selected ${@:9}"; fi; }
nginx() { :; }
systemctl() { :; }
sleep() { :; }
panel() { :; }
do_check() { :; }
do_panel() { echo "selected panel"; }
fail="$3"
do_selected "$1"`
	for _, tc := range []struct {
		action, fail, want string
	}{
		{"xray", "", "xray"},
		{"hysteria", "", "hysteria"},
		{"telemt", "", "telemt"},
		{"nginx", "", "nginx"},
		{"certbot", "", "certbot"},
		{"all-xray-telemt", "", "xray telemt"},
		{"all-xray-hysteria-telemt-nginx-certbot-panel", "", "xray hysteria telemt nginx certbot panel"},
		{"all-xray-telemt-nginx-panel", "xray", "xray"},
	} {
		out, err := exec.Command("bash", "-c", script, "_", tc.action, t.TempDir(), tc.fail).CombinedOutput()
		var got []string
		for _, line := range strings.Split(string(out), "\n") {
			if id, ok := strings.CutPrefix(line, "selected "); ok {
				got = append(got, id)
			}
		}
		if (err != nil) != (tc.fail != "") || strings.Join(got, " ") != tc.want {
			t.Fatalf("%s: %v %s", tc.action, err, out)
		}
	}
}

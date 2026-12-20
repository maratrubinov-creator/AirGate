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
		"telemt 3.5.16": "3.5.16", "nginx version: nginx/1.24.0 (Ubuntu)": "1.24.0", "no": "",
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
	if v := d.versions(); v.Modules || v.System || v.Panel || v.Checked != "" || len(v.List) != 4 {
		t.Fatalf("%+v", v)
	}
	os.WriteFile(taskDir+"/versions", []byte("checked 1796729000\nxray 2.1.0\nhysteria -\nnginx 1.28.0-1 1.28.0-1\npanel 999.0\n"), 0o600)
	v := d.versions()
	if !v.Modules || v.System || !v.Panel || v.Checked == "" || v.List[1].New() {
		t.Fatalf("%+v", v)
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

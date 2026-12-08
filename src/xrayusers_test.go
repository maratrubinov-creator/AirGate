package main

import (
	"os"
	"strings"
	"testing"
)

func TestSwitchUsers(t *testing.T) {
	dir := t.TempDir()
	// The stand-in for Xray records API calls and answers as the real one does.
	stub, calls, online := dir+"/xray", dir+"/calls", dir+"/online"
	os.WriteFile(stub, []byte(`#!/bin/sh
[ "$1" = api ] || exit 0
echo "$@" >>`+calls+`
case "$2" in
statsonlineiplist) cat `+online+` ;;
rmu) echo "Removed $(($# - 4)) user(s) in total." ;;
adu) echo "Added $(grep -o '"email"' "$4" | wc -l) user(s) in total." ;;
esac
`), 0o755)
	os.WriteFile(online, []byte(`{}`), 0o600)
	t.Setenv("XRAY_BIN", stub)
	d := NewData("example.org", "pw")
	d.Devices = []Device{{ID: "aa", UUID: "00000000-0000-4000-8000-00000000000a"}}
	marker := func() string {
		b, _ := os.ReadFile(dir + "/xray.restart")
		return string(b)
	}
	apply := func() (restarted bool, log string) {
		before := marker()
		os.Remove(calls)
		if err := renderXray(dir, d); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(calls)
		return marker() != before, string(b)
	}
	if restarted, _ := apply(); !restarted {
		t.Fatal("the first config needs a start")
	}
	d.Devices = append(d.Devices, Device{ID: "bb", UUID: "00000000-0000-4000-8000-00000000000b"})
	restarted, log := apply()
	if restarted || strings.Count(log, "api adu ") != 2 || strings.Contains(log, "rmu") {
		t.Fatal("adding a user must not restart", restarted, log)
	}
	d.Devices[1].Disabled = true
	if restarted, log = apply(); restarted || strings.Count(log, "api rmu ") != 2 {
		t.Fatal("an offline user is removed on the fly", log)
	}
	d.Devices[1].Disabled = false
	apply()
	os.WriteFile(online, []byte(`{"users":[{"email":"bb","ips":[{"ip":"192.0.2.9"}]}]}`), 0o600)
	d.Devices[1].Disabled = true
	if restarted, log = apply(); !restarted || strings.Contains(log, "rmu") {
		t.Fatal("a connected user must be cut off by a restart", log)
	}
	d.Devices[1].Disabled = false
	if restarted, _ = apply(); restarted {
		t.Fatal("adding while others are online must not restart")
	}
	// New keys: the same user leaves with the old key and returns with the new one.
	d.Devices[0].UUID = "00000000-0000-4000-8000-00000000000c"
	restarted, log = apply()
	if restarted || strings.Index(log, "rmu") > strings.Index(log, "adu") {
		t.Fatal("key change", log)
	}
	d.XHTTPPath = "/changed"
	if restarted, log = apply(); !restarted || log != "" {
		t.Fatal("other settings need a restart")
	}
	os.WriteFile(online, []byte(`broken`), 0o600)
	d.Devices[0].Disabled = true
	if restarted, _ = apply(); !restarted {
		t.Fatal("unknown who is online: restart")
	}
}

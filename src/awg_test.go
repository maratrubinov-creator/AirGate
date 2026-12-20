package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The root script applies only lines that match its list; extract that pattern.
func awgFilter(t *testing.T) *regexp.Regexp {
	b, err := os.ReadFile("../lib.sh")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^allowed='(.*)'$`).FindSubmatch(b)
	if m == nil {
		t.Fatal("no pattern in lib.sh")
	}
	return regexp.MustCompilePOSIX(string(m[1]))
}

func TestAWG(t *testing.T) {
	filter := awgFilter(t)
	d := NewData("vpn.example.org", "pw")
	d.Devices = []Device{{ID: "aa", Name: "a", UUID: newUUID(), Token: "ab"}, {ID: "bb", UUID: newUUID(), Token: "cd", Disabled: true}}
	if string(awgServerConfig(d)) != "# off\n" {
		t.Fatal("not set up")
	}
	for _, v := range []string{"3.1", "2.0"} {
		for range 200 {
			a := newAWG(40000, v)
			if err := a.validate(); err != nil {
				t.Fatal(v, err, a)
			}
			if a.S[0]+56 == a.S[1] {
				t.Fatal("S1+56 = S2")
			}
		}
		d.AWG = newAWG(40000, v)
		d.AWG.I1 = "<b 0x0a0b><r 32><t>"
		d.numberDevices()
		if err := d.Validate(); err != nil {
			t.Fatal(err)
		}
		server, client := string(awgServerConfig(d)), awgClientConfig(d, d.Devices[0])
		for _, l := range strings.Split(strings.TrimSpace(server), "\n") {
			if !filter.MatchString(l) {
				t.Fatal("root script would reject", l)
			}
		}
		if strings.Count(server, "[Peer]") != 1 || !strings.Contains(server, wgPublic(d.AWG.deviceKey(d.Devices[0]))) {
			t.Fatal("peers", server)
		}
		if !strings.Contains(client, "Endpoint = vpn.example.org:40000") || !strings.Contains(client, "Address = 10.66.66.2/32") ||
			strings.Contains(client, "HeaderProtectionKey") != (v == "3.1") {
			t.Fatal(client)
		}
	}
	for _, bad := range []string{"PostUp = reboot", "I1 = <b 0x00>; id", "AllowedIPs = 0.0.0.0/0", "Table = off", "ListenPort = 1 #"} {
		if filter.MatchString(bad) {
			t.Fatal("root script accepts", bad)
		}
	}
	a := d.Devices[0]
	d.Devices = append(d.Devices, Device{ID: "cc", UUID: newUUID(), Token: "ef"})
	d.numberDevices()
	if d.Devices[0].Num != a.Num || d.Devices[2].Num != 4 {
		t.Fatal("addresses must be stable", d.Devices)
	}
	d.SetProtocol("awg", false)
	if string(awgServerConfig(d)) != "# off\n" {
		t.Fatal("off")
	}
	key := wgPublic(d.AWG.deviceKey(a))
	now := parseAWGTransfer([]byte(key + "\t100\t900\ngarbage\n"))
	got := delta{}
	awgDelta(d, now, map[string][2]uint64{key: {40, 1000}}, got)
	if got["aa"] != [2]uint64{60, 900} { // sent counter restarted
		t.Fatal(got)
	}
}

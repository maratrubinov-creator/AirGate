package main

import (
	"os"
	"testing"
	"time"
)

func TestMonitor(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(dir+"/net", 0o755)
	os.Mkdir(dir+"/self", 0o755)
	put := func(name, text string) { os.WriteFile(dir+"/"+name, []byte(text), 0o600) }
	write := func(cpu, rx, tx string) {
		put("stat", "cpu  "+cpu+"\ncpu0 1 1 1 1 1\n")
		put("meminfo", "MemTotal: 1000 kB\nMemFree: 1 kB\nMemAvailable: 750 kB\nSwapTotal: 100 kB\nSwapFree: 60 kB\n")
		put("net/route", "Iface Destination\neth0 00000000\n")
		put("net/dev", "h\n lo: 999 0 0 0 0 0 0 0 999\n eth0: "+rx+" 0 0 0 0 0 0 0 "+tx+"\n docker0: 999 0 0 0 0 0 0 0 999\n")
	}
	put("net/snmp", "Ip: A\nIp: 1\nTcp: ActiveOpens CurrEstab InSegs\nTcp: 5 12 7\n")
	put("net/sockstat", "TCP: inuse 20\nUDP: inuse 4 mem 0\nUDPLITE: inuse 9\n")
	put("net/sockstat6", "TCP6: inuse 3\nUDP6: inuse 3\n")
	put("self/status", "Name: x\nVmRSS:\t 2048 kB\nThreads:\t7\n")
	put("uptime", "5000.5 100\n")
	mon := newMonitor()
	mon.proc = dir
	mon.services = func() map[string]unit { return map[string]unit{"vpnpanel-xray": {true, 1000, 5}} }
	mon.addresses = func(string) ([]string, []string) { return []string{"192.0.2.1"}, nil }
	mon.look()
	start := time.Now()
	write("100 0 100 800 0 0 0 0 50 0", "1000", "2000")
	mon.connected(online{VLESS: 2, Hy2: 1})
	mon.take(start)
	write("200 0 200 1400 200 0 0 0 90 0", "6000", "12000")
	mon.take(start.Add(5 * time.Second))
	s := mon.snapshot([]string{"cpu:120", "rx:120", "bad:120", "cpu:0", "cpu:999999"})
	want := map[string]float64{"cpu": 20, "ram": 25, "swap": 40, "rx": 1000, "tx": 2000, "vless": 2, "hy2": 1, "awg": 0}
	for k, v := range want {
		if s.Now[k] != v {
			t.Fatal(k, s.Now[k], v)
		}
	}
	if s.Now["disk"] <= 0 || s.TCP != 12 || s.UDP != 7 || s.Uptime != 5000 || s.PanelMem != 2048*1024 || s.PanelThr != 7 || s.RxTotal != 6000 || len(s.IP4) != 1 {
		t.Fatalf("%+v", s)
	}
	if len(s.Series) != 2 || s.Series["rx:120"].Max != 1000 || len(s.Series["cpu:120"].P) != 1 {
		t.Fatalf("%+v", s.Series)
	}
	for i := 0; i < samplesKept+10; i++ {
		mon.take(start.Add(time.Duration(i+3) * sampleEvery))
	}
	if n := len(mon.history); n != samplesKept {
		t.Fatal("limit", n)
	}
	// A long period is thinned, the peak still comes from the readings themselves.
	mon.history[len(mon.history)-500][mCPU] = 90
	long := mon.over(mCPU, 12*60*60)
	if len(long.P) > maxPoints+1 || long.Max != 90 || long.P[len(long.P)-1] != 0 || long.Every != 360 {
		t.Fatal(len(long.P), long.Max, long.Every)
	}
	if short := mon.over(mCPU, 120); len(short.P) != 60 || short.Every != 2 || short.Max != 0 {
		t.Fatalf("%+v", short)
	}
}

func TestModules(t *testing.T) {
	u := parseUnits("Id=vpnpanel-xray.service\nActiveState=active\nActiveEnterTimestampMonotonic=2500000\nMemoryCurrent=4096\n\nId=caddy.service\nActiveState=failed\nMemoryCurrent=[not set]\n")
	if u["vpnpanel-xray"] != (unit{true, 2.5, 4096}) || u["caddy"] != (unit{}) {
		t.Fatalf("%+v", u)
	}
	d := NewData("vpn.example.com", "pw")
	got := map[string]module{}
	for _, m := range d.modules(stats{Uptime: 100, units: u}) {
		got[m.Name] = m
	}
	if x := got["Xray"]; x.State != "ok" || x.Up != 97 || x.Mem != 4096 {
		t.Fatalf("%+v", x)
	}
	if got["Веб-сервер"].State != "bad" || got["Прокси Telegram"].State != "absent" || got["Панель"].State != "ok" {
		t.Fatalf("%+v", got)
	}
	if _, ok := got["nginx"]; ok {
		t.Fatal("nginx without Telegram")
	}
}

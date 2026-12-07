package main

import (
	"os"
	"testing"
	"time"
)

func TestMonitor(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(dir+"/net", 0o755)
	write := func(cpu, rx, tx string) {
		os.WriteFile(dir+"/stat", []byte("cpu  "+cpu+"\ncpu0 1 1 1 1 1\n"), 0o600)
		os.WriteFile(dir+"/meminfo", []byte("MemTotal: 1000 kB\nMemFree: 1 kB\nMemAvailable: 750 kB\n"), 0o600)
		os.WriteFile(dir+"/net/route", []byte("Iface Destination\neth0 00000000\n"), 0o600)
		os.WriteFile(dir+"/net/dev", []byte("h\n lo: 999 0 0 0 0 0 0 0 999\n eth0: "+rx+" 0 0 0 0 0 0 0 "+tx+"\n docker0: 999 0 0 0 0 0 0 0 999\n"), 0o600)
	}
	mon := newMonitor()
	mon.proc = dir
	start := time.Now()
	write("100 0 100 800 0 0 0 0 50 0", "1000", "2000")
	mon.take(start)
	write("200 0 200 1400 200 0 0 0 90 0", "6000", "12000")
	mon.take(start.Add(5 * time.Second))
	s := mon.snapshot()
	if len(s.History) != 1 {
		t.Fatal("history", s.History)
	}
	h := s.History[0]
	if h.CPU != 20 || h.RAM != 25 || h.Rx != 1000 || h.Tx != 2000 || h.Disk <= 0 {
		t.Fatalf("%+v", h)
	}
	for i := 0; i < samplesKept+10; i++ {
		mon.take(start.Add(time.Duration(i+2) * sampleEvery))
	}
	if n := len(mon.snapshot().History); n != samplesKept {
		t.Fatal("limit", n)
	}
}

package main

// Server load, read from /proc. History lives only in memory: one hour, 5 s steps.

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	sampleEvery = 5 * time.Second
	samplesKept = 720
)

type sample struct {
	CPU  float64 `json:"cpu"`  // percent
	RAM  float64 `json:"ram"`  // percent
	Disk float64 `json:"disk"` // percent
	Rx   float64 `json:"rx"`   // bytes per second
	Tx   float64 `json:"tx"`
}

type stats struct {
	History   []sample `json:"history"`
	Cores     int      `json:"cores"`
	RAMUsed   uint64   `json:"ram_used"`
	RAMTotal  uint64   `json:"ram_total"`
	DiskUsed  uint64   `json:"disk_used"`
	DiskTotal uint64   `json:"disk_total"`
	Step      int      `json:"step"`
}

type counters struct {
	busy, total, rx, tx uint64
	at                  time.Time
}

type monitor struct {
	mu   sync.Mutex
	proc string
	prev counters
	st   stats
}

func newMonitor() *monitor {
	return &monitor{proc: "/proc", st: stats{History: []sample{}, Cores: runtime.NumCPU(), Step: int(sampleEvery / time.Second)}}
}

func (mon *monitor) run() {
	mon.take(time.Now())
	for now := range time.Tick(sampleEvery) {
		mon.take(now)
	}
}

func lines(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	for s := bufio.NewScanner(f); s.Scan(); {
		out = append(out, s.Text())
	}
	return out
}

func num(s string) uint64 {
	n, _ := strconv.ParseUint(s, 10, 64)
	return n
}

// cpuTimes reads the summary line: idle and iowait count as idle; guest time is
// already inside user and nice, so only the first eight columns are summed.
func cpuTimes(proc string) (busy, total uint64) {
	for _, l := range lines(proc + "/stat") {
		f := strings.Fields(l)
		if len(f) < 6 || f[0] != "cpu" {
			continue
		}
		var idle uint64
		for i := 1; i < len(f) && i <= 8; i++ {
			total += num(f[i])
			if i == 4 || i == 5 {
				idle += num(f[i])
			}
		}
		return total - idle, total
	}
	return 0, 0
}

func memory(proc string) (used, total uint64) {
	var avail uint64
	for _, l := range lines(proc + "/meminfo") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "MemTotal:":
			total = num(f[1]) * 1024
		case "MemAvailable:":
			avail = num(f[1]) * 1024
		}
	}
	if avail > total {
		return 0, total
	}
	return total - avail, total
}

// traffic counts only the interfaces that carry a default route, so that
// bridges and tunnels do not count the same bytes twice.
func traffic(proc string) (rx, tx uint64) {
	def := map[string]bool{}
	for _, l := range lines(proc + "/net/route") {
		if f := strings.Fields(l); len(f) > 1 && f[1] == "00000000" {
			def[f[0]] = true
		}
	}
	for _, l := range lines(proc + "/net/dev") {
		name, rest, ok := strings.Cut(l, ":")
		name = strings.TrimSpace(name)
		f := strings.Fields(rest)
		if !ok || len(f) < 9 || name == "lo" || (len(def) > 0 && !def[name]) {
			continue
		}
		rx += num(f[0])
		tx += num(f[8])
	}
	return rx, tx
}

func percent(a, b uint64) float64 {
	if b == 0 {
		return 0
	}
	return float64(int(float64(a)/float64(b)*1000+0.5)) / 10
}

func (mon *monitor) take(now time.Time) {
	c := counters{at: now}
	c.busy, c.total = cpuTimes(mon.proc)
	c.rx, c.tx = traffic(mon.proc)
	used, total := memory(mon.proc)
	var fs syscall.Statfs_t
	var diskUsed, diskTotal uint64
	if syscall.Statfs("/", &fs) == nil {
		// Same arithmetic as df: blocks reserved for root are not counted as free.
		diskUsed = (fs.Blocks - fs.Bfree) * uint64(fs.Bsize)
		diskTotal = diskUsed + fs.Bavail*uint64(fs.Bsize)
	}

	mon.mu.Lock()
	defer mon.mu.Unlock()
	p := mon.prev
	mon.prev = c
	mon.st.RAMUsed, mon.st.RAMTotal, mon.st.DiskUsed, mon.st.DiskTotal = used, total, diskUsed, diskTotal
	if p.at.IsZero() {
		return // rates need two readings
	}
	s := sample{RAM: percent(used, total), Disk: percent(diskUsed, diskTotal)}
	if c.total > p.total && c.busy >= p.busy {
		s.CPU = percent(c.busy-p.busy, c.total-p.total)
	}
	if sec := now.Sub(p.at).Seconds(); sec > 0 && c.rx >= p.rx && c.tx >= p.tx {
		s.Rx, s.Tx = float64(c.rx-p.rx)/sec, float64(c.tx-p.tx)/sec
	}
	mon.st.History = append(mon.st.History, s)
	if n := len(mon.st.History); n > samplesKept {
		mon.st.History = mon.st.History[n-samplesKept:]
	}
}

func (mon *monitor) snapshot() stats {
	mon.mu.Lock()
	defer mon.mu.Unlock()
	s := mon.st
	s.History = append([]sample{}, mon.st.History...)
	return s
}

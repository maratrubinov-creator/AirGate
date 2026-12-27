package main

// Server load, read from /proc. History lives only in memory: twelve hours, 2 s steps.

import (
	"bufio"
	"context"
	"math"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	sampleEvery = 2 * time.Second
	samplesKept = 12 * 60 * 60 / 2
	maxPoints   = 120 // per chart, however long the period
	slowEvery   = 5   // samples between readings of the services and the addresses
)

// The measured values, in the order of a sample.
var metricNames = [...]string{"cpu", "ram", "swap", "disk", "rx", "tx", "vless", "hy2", "awg"}

// The services shown on the Server tab.
var unitNames = []string{"vpnpanel-xray", "vpnpanel-hy2", "vpnpanel-awg", "vpnpanel-telemt", "nginx"}

const (
	mCPU   = iota // percent
	mRAM          // percent
	mSwap         // percent
	mDisk         // percent
	mRx           // bytes per second
	mTx           // bytes per second
	mVLESS        // VPN connections
	mHy2
	mAWG
)

type sample [len(metricNames)]float64

// series is one value over one period: bucket averages for the chart, and the
// average and peak of the readings themselves.
type series struct {
	P     []float64 `json:"p"`
	Avg   float64   `json:"avg"`
	Max   float64   `json:"max"`
	Every int       `json:"every"` // seconds per point
}

type stats struct {
	Performance performance `json:"performance"`

	Now       map[string]float64 `json:"now"`
	Series    map[string]series  `json:"series"`
	Have      int                `json:"have"` // seconds of history
	Cores     int                `json:"cores"`
	Threads   int                `json:"threads"`
	MHz       float64            `json:"mhz"`
	RAMUsed   uint64             `json:"ram_used"`
	RAMTotal  uint64             `json:"ram_total"`
	SwapUsed  uint64             `json:"swap_used"`
	SwapTotal uint64             `json:"swap_total"`
	DiskUsed  uint64             `json:"disk_used"`
	DiskTotal uint64             `json:"disk_total"`
	RxTotal   uint64             `json:"rx_total"` // since the system started
	TxTotal   uint64             `json:"tx_total"`
	Uptime    uint64             `json:"uptime"` // seconds
	Modules   []module           `json:"modules"`
	TCP       uint64             `json:"tcp"` // established, the whole server
	UDP       uint64             `json:"udp"` // open ports
	PanelUp   uint64             `json:"panel_up"`
	PanelMem  uint64             `json:"panel_mem"`
	PanelThr  uint64             `json:"panel_threads"`
	IP4       []string           `json:"ip4"`
	IP6       []string           `json:"ip6"`
	units     map[string]unit
}

// unit is what systemd says about a service.
type unit struct {
	Active bool
	Since  float64 // seconds after boot
	Mem    uint64
}

type counters struct {
	busy, total, rx, tx uint64
	at                  time.Time
}

type monitor struct {
	mu        sync.Mutex
	proc      string
	started   time.Time
	prev      counters
	cache     map[[2]int]series // limited to standard periods, valid for one sample
	history   []sample
	taken     int // samples ever, so that chart buckets do not shift
	st        stats
	units     map[string]unit
	vpn       online // VPN connections, as last collected
	addresses func(proc string) (ip4, ip6 []string)
	services  func() map[string]unit
}

func newMonitor() *monitor {
	mon := &monitor{proc: "/proc", started: time.Now(), addresses: addresses, services: services}
	mon.st.Cores, mon.st.Threads, mon.st.MHz = processor(mon.proc)
	return mon
}

func (mon *monitor) run() {
	mon.take(time.Now())
	mon.look()
	n := 0
	for now := range time.Tick(sampleEvery) {
		mon.take(now)
		if n++; n%slowEvery == 0 {
			mon.look()
		}
	}
}

// look reads what changes rarely or costs a process to ask.
func (mon *monitor) look() {
	units := mon.services()
	ip4, ip6 := mon.addresses(mon.proc)
	mon.mu.Lock()
	defer mon.mu.Unlock()
	mon.units, mon.st.IP4, mon.st.IP6 = units, ip4, ip6
}

// services asks systemd about all of them at once.
func services() map[string]unit {
	args := []string{"show", "-p", "Id", "-p", "ActiveState", "-p", "ActiveEnterTimestampMonotonic", "-p", "MemoryCurrent"}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", append(args, unitNames...)...).Output()
	if err != nil {
		return nil
	}
	return parseUnits(string(out))
}

// parseUnits reads the blocks of "systemctl show", one per unit.
func parseUnits(out string) map[string]unit {
	units := map[string]unit{}
	for _, block := range strings.Split(out, "\n\n") {
		var id string
		var u unit
		for _, l := range strings.Split(block, "\n") {
			k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
			switch k {
			case "Id":
				id = strings.TrimSuffix(v, ".service")
			case "ActiveState":
				u.Active = v == "active"
			case "ActiveEnterTimestampMonotonic":
				u.Since = float64(num(v)) / 1e6
			case "MemoryCurrent": // "[not set]" reads as 0
				u.Mem = num(v)
			}
		}
		if id != "" {
			units[id] = u
		}
	}
	return units
}

func (mon *monitor) connected(o online) {
	mon.mu.Lock()
	defer mon.mu.Unlock()
	mon.vpn = o
}

// addresses lists the server's own addresses on the interfaces that lead out.
// Public ones are preferred: behind NAT only the private address is known.
func addresses(proc string) (ip4, ip6 []string) {
	def := defaultRoutes(proc)
	var private []string
	list, _ := net.Interfaces()
	for _, i := range list {
		if i.Flags&net.FlagLoopback != 0 || (len(def) > 0 && !def[i.Name]) {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || !n.IP.IsGlobalUnicast() {
				continue
			}
			switch {
			case n.IP.To4() == nil:
				if !n.IP.IsPrivate() {
					ip6 = append(ip6, n.IP.String())
				}
			case n.IP.IsPrivate():
				private = append(private, n.IP.String())
			default:
				ip4 = append(ip4, n.IP.String())
			}
		}
	}
	if len(ip4) == 0 {
		ip4 = private
	}
	return ip4, ip6
}

// processor counts physical cores and threads; MHz is 0 where it is not told.
func processor(proc string) (cores, threads int, mhz float64) {
	threads = runtime.NumCPU()
	seen := map[string]bool{}
	var socket string
	for _, l := range lines(proc + "/cpuinfo") {
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "physical id":
			socket = v
		case "core id":
			seen[socket+"/"+v] = true
		case "cpu MHz":
			if mhz == 0 {
				mhz, _ = strconv.ParseFloat(v, 64)
			}
		}
	}
	if cores = len(seen); cores == 0 || cores > threads {
		cores = threads
	}
	return cores, threads, mhz
}

// sockets counts established TCP connections and open UDP sockets, IPv4 and IPv6.
func sockets(proc string) (tcp, udp uint64) {
	var column int
	for _, l := range lines(proc + "/net/snmp") {
		f := strings.Fields(l)
		if len(f) == 0 || f[0] != "Tcp:" {
			continue
		}
		if column == 0 {
			for i, name := range f {
				if name == "CurrEstab" {
					column = i
				}
			}
		} else if column < len(f) {
			tcp = num(f[column])
		}
	}
	for _, file := range []string{"/net/sockstat", "/net/sockstat6"} {
		for _, l := range lines(proc + file) {
			if f := strings.Fields(l); len(f) > 2 && (f[0] == "UDP:" || f[0] == "UDP6:") && f[1] == "inuse" {
				udp += num(f[2])
			}
		}
	}
	return tcp, udp
}

// own reads the memory and threads of the panel itself.
func own(proc string) (mem, threads uint64) {
	for _, l := range lines(proc + "/self/status") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "VmRSS:":
			mem = num(f[1]) * 1024
		case "Threads:":
			threads = num(f[1])
		}
	}
	return mem, threads
}

func uptime(proc string) float64 {
	for _, l := range lines(proc + "/uptime") {
		if f := strings.Fields(l); len(f) > 0 {
			v, _ := strconv.ParseFloat(f[0], 64)
			return v
		}
	}
	return 0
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

func memory(proc string) (used, total, swapUsed, swapTotal uint64) {
	var avail, swapFree uint64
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
		case "SwapTotal:":
			swapTotal = num(f[1]) * 1024
		case "SwapFree:":
			swapFree = num(f[1]) * 1024
		}
	}
	if avail <= total {
		used = total - avail
	}
	if swapFree <= swapTotal {
		swapUsed = swapTotal - swapFree
	}
	return used, total, swapUsed, swapTotal
}

// defaultRoutes names the interfaces that carry an IPv4 default route.
func defaultRoutes(proc string) map[string]bool {
	def := map[string]bool{}
	for _, l := range lines(proc + "/net/route") {
		if f := strings.Fields(l); len(f) > 1 && f[1] == "00000000" {
			def[f[0]] = true
		}
	}
	return def
}

// traffic counts only the interfaces that carry a default route, so that
// bridges and tunnels do not count the same bytes twice.
func traffic(proc string) (rx, tx uint64) {
	def := defaultRoutes(proc)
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
	return round(float64(a) / float64(b) * 100)
}

func round(v float64) float64 { return math.Round(v*10) / 10 }

func (mon *monitor) take(now time.Time) {
	c := counters{at: now}
	c.busy, c.total = cpuTimes(mon.proc)
	c.rx, c.tx = traffic(mon.proc)
	used, total, swapUsed, swapTotal := memory(mon.proc)
	tcp, udp := sockets(mon.proc)
	perf := readPerformance(mon.proc)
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
	st := &mon.st
	st.Performance = perf
	st.RAMUsed, st.RAMTotal, st.SwapUsed, st.SwapTotal = used, total, swapUsed, swapTotal
	st.DiskUsed, st.DiskTotal, st.RxTotal, st.TxTotal = diskUsed, diskTotal, c.rx, c.tx
	if p.at.IsZero() {
		return // rates need two readings
	}
	s := sample{mRAM: percent(used, total), mSwap: percent(swapUsed, swapTotal), mDisk: percent(diskUsed, diskTotal),
		mVLESS: float64(mon.vpn.VLESS), mHy2: float64(mon.vpn.Hy2), mAWG: float64(mon.vpn.AWG)}
	st.TCP, st.UDP = tcp, udp
	if c.total > p.total && c.busy >= p.busy {
		s[mCPU] = percent(c.busy-p.busy, c.total-p.total)
	}
	if sec := now.Sub(p.at).Seconds(); sec > 0 && c.rx >= p.rx && c.tx >= p.tx {
		s[mRx], s[mTx] = float64(c.rx-p.rx)/sec, float64(c.tx-p.tx)/sec
	}
	mon.history = append(mon.history, s)
	mon.taken++
	clear(mon.cache)
	if n := len(mon.history); n > samplesKept {
		mon.history = mon.history[n-samplesKept:]
	}
}

// over summarises one value over the last seconds; the caller holds the lock.
func (mon *monitor) over(metric, seconds int) series {
	step := int(sampleEvery / time.Second)
	window := max(seconds/step, 1)
	size := max((window+maxPoints-1)/maxPoints, 1)
	out := series{P: make([]float64, 0, maxPoints+1), Every: size * step}
	n := min(window, len(mon.history))
	first := mon.taken - n // number of the oldest sample in the window
	var sum, bucket float64
	count := 0
	windowData := mon.history[len(mon.history)-n:]
	for i := range windowData {
		v := windowData[i][metric]
		sum += v
		out.Max = max(out.Max, v)
		bucket += v
		count++
		if (first+i+1)%size == 0 || i == n-1 {
			out.P = append(out.P, round(bucket/float64(count)))
			bucket, count = 0, 0
		}
	}
	if n > 0 {
		out.Avg = round(sum / float64(n))
	}
	out.Max = round(out.Max)
	return out
}

// cachedSeries runs under mon.mu. Results are immutable while responses
// are encoded. Keep arbitrary custom periods out of the shared cache.
func (mon *monitor) cachedSeries(metric, seconds int) series {
	switch seconds {
	case 120, 300, 1800, 3600, 21600, 43200:
	default:
		return mon.over(metric, seconds)
	}
	key := [2]int{metric, seconds}
	if hit, ok := mon.cache[key]; ok {
		return hit
	}
	if mon.cache == nil {
		mon.cache = make(map[[2]int]series)
	}
	result := mon.over(metric, seconds)
	mon.cache[key] = result
	return result
}

// snapshot answers with the current values and the requested "value:seconds".
func (mon *monitor) snapshot(want []string) stats {
	mem, threads := own(mon.proc)
	up := uptime(mon.proc)
	mon.mu.Lock()
	defer mon.mu.Unlock()
	s := mon.st
	s.Now, s.Series = map[string]float64{}, map[string]series{}
	s.Have = len(mon.history) * int(sampleEvery/time.Second)
	if n := len(mon.history); n > 0 {
		for i, name := range metricNames {
			s.Now[name] = round(mon.history[n-1][i])
		}
	}
	for _, q := range want {
		name, period, _ := strings.Cut(q, ":")
		seconds, err := strconv.Atoi(period)
		for i, known := range metricNames {
			if err == nil && name == known && seconds > 0 && seconds <= 12*60*60 {
				s.Series[q] = mon.cachedSeries(i, seconds)
			}
		}
	}
	s.Uptime, s.PanelMem, s.PanelThr = uint64(up), mem, threads
	s.PanelUp = uint64(time.Since(mon.started).Seconds())
	s.units = mon.units
	s.IP4 = append([]string{}, s.IP4...)
	s.IP6 = append([]string{}, s.IP6...)
	return s
}

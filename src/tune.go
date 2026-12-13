package main

// Expert mode: finer settings of the protocols. The zero value of each keeps the
// configs as they were without it.

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Tune holds the expert settings.
type Tune struct {
	XPad      string `json:"xhttp_padding,omitempty"`   // "100-1000" bytes
	XConc     int    `json:"xhttp_streams,omitempty"`   // streams per connection, replaces the connection limit
	XKeep     int    `json:"xhttp_keepalive,omitempty"` // seconds
	XPost     int    `json:"xhttp_post,omitempty"`      // bytes per POST in packet-up
	VTimeDiff int    `json:"reality_time_diff,omitempty"`
	VNoSniff  bool   `json:"vision_no_sniffing,omitempty"`
	TLSMode   string `json:"tls_mode,omitempty"`
	TLSALPN   string `json:"tls_alpn,omitempty"`
	TLSPad    string `json:"tls_padding,omitempty"`
	HyIdle    int    `json:"hy2_idle,omitempty"` // seconds
	HyUDPIdle int    `json:"hy2_udp_idle,omitempty"`
	HyNoUDP   bool   `json:"hy2_no_udp,omitempty"`
	HyNoMTU   bool   `json:"hy2_no_mtu_discovery,omitempty"`
	HyBBR     bool   `json:"hy2_ignore_bandwidth,omitempty"`
	AWGKeep   int    `json:"awg_keepalive,omitempty"`
	// The obfuscation as it was before being typed in by hand.
	AWGBase *awgObf `json:"awg_base,omitempty"`
}

type awgObf struct {
	Jc, Jmin, Jmax int
	S              [4]int
	H              [4]string
}

// protoState is every protocol setting, kept when expert mode is entered so that
// all changes can be undone. Keys, users and switches are not part of it.
type protoState struct {
	Tune        Tune     `json:"tune"`
	XPath       string   `json:"xhttp_path"`
	XMode       string   `json:"xhttp_mode"`
	XMux        int      `json:"xhttp_mux"`
	HyObfs      string   `json:"hy2_obfs"`
	HyUp        int      `json:"hy2_up"`
	HyDown      int      `json:"hy2_down"`
	HyPort      int      `json:"hy2_port"`
	HyHop       string   `json:"hy2_hop"`
	Fingerprint string   `json:"fingerprint"`
	AWG         *awgData `json:"awg,omitempty"`
}

var tlsALPNs = []string{"h2", "h2,http/1.1"}

func (d *Data) state() *protoState {
	s := &protoState{Tune: d.Tune, XPath: d.XHTTPPath, XMode: d.XMode, XMux: d.XMux, HyObfs: d.HyObfs,
		HyUp: d.HyUp, HyDown: d.HyDown, HyPort: d.HyPortSet, HyHop: d.HyHop, Fingerprint: d.Fingerprint}
	if d.AWG != nil {
		a := *d.AWG
		s.AWG = &a
	}
	return s
}

// undoExpert returns to the settings saved on entering expert mode.
func (d *Data) undoExpert() {
	s := d.Before
	if s == nil {
		return
	}
	d.Tune, d.XHTTPPath, d.XMode, d.XMux, d.HyObfs = s.Tune, s.XPath, s.XMode, s.XMux, s.HyObfs
	d.HyUp, d.HyDown, d.HyPortSet, d.HyHop, d.Fingerprint = s.HyUp, s.HyDown, s.HyPort, s.HyHop, s.Fingerprint
	// AmneziaWG installed since then stays: there is nothing to go back to.
	if s.AWG != nil && d.AWG != nil {
		a := *s.AWG
		d.AWG = &a
	}
}

// baseTune drops every expert setting. The ordinary ones stay.
func (d *Data) baseTune() {
	if b := d.Tune.AWGBase; b != nil && d.AWG != nil {
		a := *d.AWG
		a.Jc, a.Jmin, a.Jmax, a.S, a.H = b.Jc, b.Jmin, b.Jmax, b.S, b.H
		d.AWG = &a
	}
	d.Tune = Tune{}
}

// span reads "from-to" and reports whether both fit the limits.
func span(v string, low, high uint64) (from, to uint64, ok bool) {
	a, b, found := strings.Cut(v, "-")
	if !found {
		b = a
	}
	from, e1 := strconv.ParseUint(a, 10, 64)
	to, e2 := strconv.ParseUint(b, 10, 64)
	return from, to, e1 == nil && e2 == nil && from >= low && from <= to && to <= high
}

func (t Tune) validate() error {
	in := func(v, low, high int) bool { return v == 0 || v >= low && v <= high }
	for _, pad := range []string{t.XPad, t.TLSPad} {
		if _, _, ok := span(pad, 1, 2000); pad != "" && (!ok || !strings.Contains(pad, "-")) {
			return errors.New("набивка: диапазон вида 100-1000, от 1 до 2000 байт")
		}
	}
	switch {
	case !in(t.XConc, 1, 64):
		return errors.New("потоков на соединение: от 1 до 64")
	case !in(t.XKeep, 10, 600):
		return errors.New("keep-alive XHTTP: от 10 до 600 секунд")
	case !in(t.XPost, 65536, 1000000):
		return errors.New("размер POST: от 65536 до 1000000 байт")
	case !in(t.VTimeDiff, 30, 3600):
		return errors.New("расхождение времени: от 30 до 3600 секунд")
	case t.TLSMode != "" && !slices.Contains(xhttpModes, t.TLSMode):
		return errors.New("неизвестный режим XHTTP")
	case t.TLSALPN != "" && !slices.Contains(tlsALPNs, t.TLSALPN):
		return errors.New("неизвестный ALPN")
	case !in(t.HyIdle, 4, 120):
		return errors.New("таймаут простоя Hysteria: от 4 до 120 секунд")
	case !in(t.HyUDPIdle, 2, 600):
		return errors.New("таймаут UDP: от 2 до 600 секунд")
	case !in(t.AWGKeep, 10, 600):
		return errors.New("keepalive AmneziaWG: от 10 до 600 секунд")
	}
	return nil
}

// xhttpExtra is what an app has to know besides the path and the mode.
func xhttpExtra(pad string, post int) m {
	e := m{}
	if pad != "" {
		e["xPaddingBytes"] = pad
	}
	if post > 0 {
		e["scMaxEachPostBytes"] = post
	}
	return e
}

func (d *Data) xmux() m {
	x := m{"maxConnections": d.XHTTPMux()}
	if d.Tune.XConc > 0 {
		x = m{"maxConcurrency": d.Tune.XConc} // Xray takes one of the two
	}
	if d.Tune.XKeep > 0 {
		x["hKeepAlivePeriod"] = d.Tune.XKeep
	}
	return x
}

func (d *Data) tlsMode() string { return cmp.Or(d.Tune.TLSMode, "auto") }
func (d *Data) tlsALPN() string { return cmp.Or(d.Tune.TLSALPN, "h2") }

// number reads a form field: empty is the default, rubbish is refused later.
func (p *post) number(k string) int {
	v := strings.TrimSpace(p.field(k))
	if v == "" {
		return 0
	}
	n, e := strconv.Atoi(v)
	if e != nil || n < 0 {
		return -1
	}
	return n
}

func (p *post) text(k string) string { return strings.TrimSpace(p.field(k)) }

// netPorts is what the root helper has to open.
func netPorts(d *Data) string {
	s := fmt.Sprint(d.HyPort(), d.HyHop)
	if d.AWG != nil {
		s += fmt.Sprint(" ", d.AWG.Port, d.AWG.MTU)
	}
	return s
}

// applyPorts applies a change and asks the helper to open new ports.
func (p *post) applyPorts(change func(*Data)) error {
	before := netPorts(p.s.data)
	err := p.s.apply(change)
	if err == nil && netPorts(p.s.data) != before {
		err = request(p.s.dir, "net")
	}
	return err
}

func expertMode(p *post) error {
	switch do := p.field("do"); {
	case do == "on" && p.s.data.Before == nil:
		return p.s.apply(func(d *Data) { d.Before = d.state() })
	case do == "keep":
		return p.s.apply(func(d *Data) { d.Before = nil })
	case do == "undo" && p.confirmed():
		return p.applyPorts((*Data).undoExpert)
	case do == "base" && p.confirmed():
		return p.s.apply((*Data).baseTune)
	}
	return nil
}

// tune applies a change that only expert mode allows.
func (p *post) tune(change func(*Data)) error {
	if p.s.data.Before == nil {
		return errors.New("сначала включите экспертный режим")
	}
	return p.s.apply(change)
}

func tuneXHTTP(p *post) error {
	return p.tune(func(d *Data) {
		d.Tune.XPad = p.text("pad")
		d.Tune.XConc, d.Tune.XKeep, d.Tune.XPost = p.number("streams"), p.number("keep"), p.number("postsize")
	})
}

func tuneVision(p *post) error {
	return p.tune(func(d *Data) {
		d.Tune.VTimeDiff, d.Tune.VNoSniff = p.number("timediff"), p.field("sniff") != "yes"
	})
}

func tuneTLS(p *post) error {
	return p.tune(func(d *Data) {
		d.Tune.TLSMode, d.Tune.TLSALPN, d.Tune.TLSPad = p.field("mode"), p.field("alpn"), p.text("pad")
	})
}

func tuneHysteria(p *post) error {
	return p.tune(func(d *Data) {
		d.Tune.HyIdle, d.Tune.HyUDPIdle = p.number("idle"), p.number("udpidle")
		d.Tune.HyNoUDP, d.Tune.HyNoMTU, d.Tune.HyBBR = p.field("noudp") == "yes", p.field("nomtu") == "yes", p.field("bbr") == "yes"
	})
}

// tuneAWG takes the obfuscation values typed in by hand.
func tuneAWG(p *post) error {
	old := p.s.data.AWG
	if old == nil {
		return nil
	}
	a := *old
	a.Jc, a.Jmin, a.Jmax = p.number("jc"), p.number("jmin"), p.number("jmax")
	for i := range a.S {
		a.S[i] = p.number("s" + strconv.Itoa(i+1))
	}
	if a.S[0]+56 == a.S[1] {
		return errors.New("S2 не должен быть равен S1 + 56")
	}
	if a.Version == "2.0" { // 3.1 encrypts the headers, they are fixed
		var used [4][2]uint64
		for i := range a.H {
			a.H[i] = p.text("h" + strconv.Itoa(i+1))
			from, to, ok := span(a.H[i], 5, 4294967295)
			if !ok {
				return errors.New("H1–H4: число или диапазон от 5 до 4294967295")
			}
			for _, u := range used[:i] {
				if from <= u[1] && to >= u[0] {
					return errors.New("диапазоны H1–H4 не должны пересекаться")
				}
			}
			used[i] = [2]uint64{from, to}
		}
	}
	return p.tune(func(d *Data) {
		d.Tune.AWGKeep = p.number("keep")
		if a.Jc != old.Jc || a.Jmin != old.Jmin || a.Jmax != old.Jmax || a.S != old.S || a.H != old.H {
			if d.Tune.AWGBase == nil {
				d.Tune.AWGBase = &awgObf{old.Jc, old.Jmin, old.Jmax, old.S, old.H}
			}
			d.AWG = &a
		}
	})
}

package main

// AmneziaWG: the official kernel module. The panel only describes the interface;
// a root script accepts that description line by line and applies it.

import (
	"bytes"
	"cmp"
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	awgNet   = "10.66.66." // the server is .1, devices get .2 and up
	awgIface = "vpnawg"
)

type awgData struct {
	Private string    `json:"private"`
	Port    int       `json:"port"`
	Version string    `json:"version"` // "3.1" or "2.0"
	Jc      int       `json:"jc"`
	Jmin    int       `json:"jmin"`
	Jmax    int       `json:"jmax"`
	S       [4]int    `json:"s"`
	H       [4]string `json:"h"`
	HPKey   string    `json:"hp_key"`
	I1      string    `json:"i1,omitempty"`
	DNS     string    `json:"dns"`
	MTU     int       `json:"mtu"`
}

var (
	i1Re  = regexp.MustCompile(`^(<(b 0x([0-9a-f]{2})+|r [0-9]{1,3}|rc [0-9]{1,3}|rd [0-9]{1,3}|t)>){1,20}$`)
	hRe   = regexp.MustCompile(`^[0-9]{1,10}(-[0-9]{1,10})?$`)
	keyRe = regexp.MustCompile(`^[A-Za-z0-9+/]{43}=$`)
)

var sysNet = "/sys/class/net"

func wgKey(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func clamp(b []byte) []byte {
	b[0] &= 248
	b[31] = b[31]&127 | 64
	return b
}

func wgPublic(private string) string {
	b, err := base64.StdEncoding.DecodeString(private)
	if err != nil {
		return ""
	}
	k, err := ecdh.X25519().NewPrivateKey(b)
	if err != nil {
		return ""
	}
	return wgKey(k.PublicKey().Bytes())
}

// Device keys are derived, so nothing new is stored and removal revokes them.
func (a *awgData) deviceKey(x Device) string {
	h := sha256.Sum256([]byte("awg:" + a.Private + ":" + x.UUID))
	return wgKey(clamp(h[:]))
}

func (a *awgData) psk(x Device) string {
	h := sha256.Sum256([]byte("awg-psk:" + a.Private + ":" + x.UUID))
	return wgKey(h[:])
}

// newAWG picks random obfuscation values for one server.
func newAWG(port int, version string) *awgData {
	a := &awgData{Private: wgKey(clamp(randBytes(32))), Port: port, Version: version, DNS: "1.1.1.1", MTU: 1280, HPKey: wgKey(randBytes(32))}
	a.shuffle()
	return a
}

func (a *awgData) shuffle() {
	a.pick()
	// The two handshake messages must not end up the same size.
	for a.S[0]+56 == a.S[1] {
		a.pick()
	}
}

func (a *awgData) pick() {
	a.Jc, a.Jmin, a.Jmax = 4+rand.IntN(5), 8+rand.IntN(12), 60+rand.IntN(60)
	if a.Version == "3.1" {
		// Headers are encrypted; padding must be at least the 12-byte nonce.
		a.S = [4]int{15 + rand.IntN(60), 80 + rand.IntN(60), 12 + rand.IntN(30), 12 + rand.IntN(8)}
		a.H = [4]string{"1", "2", "3", "4"}
		return
	}
	a.S = [4]int{15 + rand.IntN(40), 70 + rand.IntN(60), 12 + rand.IntN(30), 4 + rand.IntN(12)}
	for i := range a.H {
		// Four ranges that cannot overlap.
		start := 5 + i*500_000_000 + rand.IntN(400_000_000)
		a.H[i] = fmt.Sprintf("%d-%d", start, start+1000+rand.IntN(50_000_000))
	}
}

func (a *awgData) validate() error {
	if !keyRe.MatchString(a.Private) || !keyRe.MatchString(a.HPKey) {
		return errors.New("неверный ключ AmneziaWG")
	}
	if a.Port != portPublic && (a.Port < 1024 || a.Port > 65535) {
		return errors.New("порт AmneziaWG: от 1024 до 65535")
	}
	if a.Version != "3.1" && a.Version != "2.0" {
		return errors.New("версия AmneziaWG: 3.1 или 2.0")
	}
	if a.Jc < 1 || a.Jc > 128 || a.Jmin < 1 || a.Jmin >= a.Jmax || a.Jmax > 1280 {
		return errors.New("Jc: 1–128, Jmin меньше Jmax, Jmax до 1280")
	}
	for _, s := range a.S {
		if s < 0 || s > 1100 || a.Version == "3.1" && s < 12 {
			return errors.New("неверные S1–S4")
		}
	}
	for _, h := range a.H {
		if !hRe.MatchString(h) {
			return errors.New("неверные H1–H4")
		}
	}
	if a.I1 != "" && (len(a.I1) > 1500 || !i1Re.MatchString(a.I1)) {
		return errors.New("I1 записывается тегами, например <b 0x1234><r 32>")
	}
	if ip, err := netip.ParseAddr(a.DNS); err != nil || !ip.Is4() {
		return errors.New("DNS: адрес IPv4")
	}
	if a.MTU < 1200 || a.MTU > 1420 {
		return errors.New("MTU: от 1200 до 1420")
	}
	return nil
}

// numberDevices gives every device a stable address inside the tunnel.
func (d *Data) numberDevices() {
	used := map[int]bool{}
	for _, x := range d.Devices {
		used[x.Num] = true
	}
	next := 2
	d.Devices = slices.Clone(d.Devices)
	for i := range d.Devices {
		if d.Devices[i].Num != 0 {
			continue
		}
		for used[next] {
			next++
		}
		if next > 254 {
			return
		}
		d.Devices[i].Num, used[next] = next, true
	}
}

func (a *awgData) obfuscation(b *bytes.Buffer) {
	fmt.Fprintf(b, "Jc = %d\nJmin = %d\nJmax = %d\n", a.Jc, a.Jmin, a.Jmax)
	for i, s := range a.S {
		fmt.Fprintf(b, "S%d = %d\n", i+1, s)
	}
	for i, h := range a.H {
		fmt.Fprintf(b, "H%d = %s\n", i+1, h)
	}
	if a.I1 != "" {
		fmt.Fprintf(b, "I1 = %s\n", a.I1)
	}
	if a.Version == "3.1" {
		fmt.Fprintf(b, "HeaderProtectionKey = %s\nRandomTrailers = on\n", a.HPKey)
	}
}

// awgServerConfig is what "awg setconf" reads. "# off" asks to remove the interface.
func awgServerConfig(d *Data) []byte {
	a := d.AWG
	if a == nil || !d.On("awg") {
		return []byte("# off\n")
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "[Interface]\nPrivateKey = %s\nListenPort = %d\n", a.Private, a.Port)
	a.obfuscation(&b)
	for _, x := range d.Devices {
		if d.Has(x, "awg") && x.Num != 0 {
			fmt.Fprintf(&b, "[Peer]\nPublicKey = %s\nPresharedKey = %s\nAllowedIPs = %s%d/32\n", wgPublic(a.deviceKey(x)), a.psk(x), awgNet, x.Num)
		}
	}
	return b.Bytes()
}

func awgClientConfig(d *Data, x Device) string {
	a := d.AWG
	var b bytes.Buffer
	fmt.Fprintf(&b, "[Interface]\nPrivateKey = %s\nAddress = %s%d/32\nDNS = %s\nMTU = %d\n", a.deviceKey(x), awgNet, x.Num, a.DNS, a.MTU)
	a.obfuscation(&b)
	fmt.Fprintf(&b, "\n[Peer]\nPublicKey = %s\nPresharedKey = %s\nAllowedIPs = 0.0.0.0/0, ::/0\nEndpoint = %s:%d\nPersistentKeepalive = %d\n",
		wgPublic(a.Private), a.psk(x), d.Domain, a.Port, cmp.Or(d.Tune.AWGKeep, 25))
	return b.String()
}

func awgReady() bool {
	_, err := os.Stat(filepath.Join(taskDir, "awg-ready"))
	return err == nil
}

// renderAWG tells systemd that the interface description has changed.
// enableAWG creates the AmneziaWG settings, or moves them to another version.
func (d *Data) enableAWG(version string) {
	if d.AWG == nil {
		from, to := d.hop()
		port := 30000 + rand.IntN(19999)
		for port == d.HyPort() || port >= from && port <= to {
			port = 30000 + rand.IntN(19999)
		}
		d.AWG = newAWG(port, version)
	} else if d.AWG.Version != version {
		a := *d.AWG
		a.Version = version
		a.shuffle()
		d.AWG, d.Tune.AWGBase = &a, nil
	}
	d.numberDevices()
	d.SetProtocol("awg", true)
}

func renderAWG(dir string, d *Data) error {
	if d.AWG == nil {
		return nil
	}
	path, b := filepath.Join(dir, "awg.sync"), []byte(fmt.Sprintf("%x\n", sha256.Sum256(awgServerConfig(d))))
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, b) {
		return nil
	}
	return writeAtomic(path, b, 0o600)
}

// parseAWGTransfer reads "awg show transfer": public key, received, sent.
func parseAWGTransfer(b []byte) map[string][2]uint64 {
	out := map[string][2]uint64{}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) == 3 && keyRe.MatchString(f[0]) {
			out[f[0]] = [2]uint64{num(f[1]), num(f[2])}
		}
	}
	return out
}

// awgDelta turns counters that grow since the interface came up into increments.
func awgDelta(d *Data, now, last map[string][2]uint64, into delta) {
	if d.AWG == nil {
		return
	}
	for _, x := range d.Devices {
		key := wgPublic(d.AWG.deviceKey(x))
		v, ok := now[key]
		if !ok {
			continue
		}
		for i := range v {
			if p := last[key][i]; v[i] >= p {
				v[i] -= p
			}
		}
		u := into[x.ID]
		into[x.ID] = [2]uint64{u[0] + v[0], u[1] + v[1]}
	}
}

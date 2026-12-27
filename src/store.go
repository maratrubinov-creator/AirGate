package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

type Device struct {
	SubTitle string `json:"sub_title,omitempty"`
	SubUntil string `json:"sub_until,omitempty"`
	SubOff   bool   `json:"sub_off,omitempty"`
	Refresh  int    `json:"refresh_hours,omitempty"`

	ID       string `json:"id"`
	Name     string `json:"name"`
	Group    string `json:"group,omitempty"`
	Note     string `json:"note,omitempty"`
	UUID     string `json:"uuid"`
	Token    string `json:"token"`
	Disabled bool   `json:"disabled"`
	Num      int    `json:"num,omitempty"` // address in the AmneziaWG tunnel
	// Protocols switched off for this user only.
	Off []string `json:"off_protocols,omitempty"`
	// Limits: the last day of access (YYYY-MM-DD) and the traffic of a month in GiB.
	Expires string `json:"expires,omitempty"`
	QuotaGB int    `json:"quota_gb,omitempty"`
	// Cut is why the panel switched the user off itself: "expired" or "quota".
	Cut string `json:"cut,omitempty"`
}

// Protocols that can be switched per user. Both Telegram proxies use one secret,
// so they share one switch.
var userProtocols = []string{"xhttp", "xhttptls", "vision", "hy2", "awg", "tg"}

func (x Device) Allows(p string) bool { return !slices.Contains(x.Off, p) }

// Offers tells whether the protocol is part of what this user is given.
func (d *Data) Offers(x Device, p string) bool { return x.Allows(p) && (p == "tg" || d.On(p)) }

// Has tells whether the server accepts the user over the protocol right now.
func (d *Data) Has(x Device, p string) bool { return !x.Disabled && d.Offers(x, p) }

func (d *Data) SetUserProtocol(id, p string, on bool) {
	for i := range d.Devices {
		if x := &d.Devices[i]; x.ID == id {
			x.Off = slices.DeleteFunc(slices.Clone(x.Off), func(v string) bool { return v == p })
			if !on {
				x.Off = append(x.Off, p)
			}
		}
	}
}

type Data struct {
	confirmRecovery bool // never serialized

	Version     int      `json:"version"`
	Domain      string   `json:"domain"`
	PanelPath   string   `json:"panel_path"`
	PassSalt    string   `json:"pass_salt"`
	PassHash    string   `json:"pass_hash"`
	RealityPriv string   `json:"reality_private"`
	RealityPub  string   `json:"reality_public"`
	ShortID     string   `json:"short_id"`
	EncPriv     string   `json:"enc_private"`
	EncPub      string   `json:"enc_public"`
	XHTTPPath   string   `json:"xhttp_path"`
	Fingerprint string   `json:"fingerprint"`
	Devices     []Device `json:"devices"`
	TgWeb       string   `json:"telegram_web,omitempty"` // empty: Telegram proxies are off
	TgTLS       string   `json:"telegram_tls,omitempty"`
	Reserve     string   `json:"reserve_path,omitempty"` // secret path of XHTTP over TLS
	ReserveTail string   `json:"reserve_tail,omitempty"` // its part that changes with the keys
	TgIP        string   `json:"telegram_ip,omitempty"`
	Off         []string `json:"off_protocols,omitempty"`
	Paused      bool     `json:"paused,omitempty"`      // the whole VPN is switched off in the settings
	BackupOn    bool     `json:"backup_on,omitempty"`   // daily copies of the settings, off by default
	BackupKeep  int      `json:"backup_keep,omitempty"` // how many copies to keep, 0: seven
	Compact     bool     `json:"compact,omitempty"`     // shared panel density, standard by default
	TimeZone    string   `json:"time_zone,omitempty"`   // of the dates in the panel, empty: as on the server
	// Protocol settings; the zero value of each is the default.
	HyObfs    string   `json:"hy2_obfs,omitempty"` // Salamander password, empty: off
	HyUp      int      `json:"hy2_up,omitempty"`   // limit per device, Mbit/s: server to device
	HyDown    int      `json:"hy2_down,omitempty"` // device to server
	HyPortSet int      `json:"hy2_port,omitempty"`
	HyHop     string   `json:"hy2_hop,omitempty"` // "20000-30000": UDP ports redirected to Hysteria
	XMode     string   `json:"xhttp_mode,omitempty"`
	XMux      int      `json:"xhttp_mux,omitempty"`
	AWG       *awgData `json:"awg,omitempty"`
	Tune      Tune     `json:"tune,omitzero"`
	// Set while expert mode is on: the settings to return to.
	Before *protoState `json:"expert_before,omitempty"`
}

// Protocols that can be switched off in the panel. Everything is on by default.
var protocols = []string{"xhttp", "xhttptls", "vision", "hy2", "awg", "tgweb", "tgtls"}

func (d *Data) On(p string) bool { return !d.Paused && d.Enabled(p) && (p != "tgtls" || mtproto) }

// mtproto brings MTProto Fake TLS back into the panel. It is off because the
// filtering in Russia drops it; the code stays for the day it gets through.
var mtproto = false

// Enabled is the switch of a protocol itself, whether or not the VPN is paused.
func (d *Data) Enabled(p string) bool { return !slices.Contains(d.Off, p) }

func (d *Data) SetProtocol(p string, on bool) {
	d.Off = slices.DeleteFunc(slices.Clone(d.Off), func(x string) bool { return x == p })
	if !on {
		d.Off = append(d.Off, p)
	}
}

var fingerprints = []string{"firefox", "chrome", "safari", "edge"}

var (
	domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
	hexRe    = regexp.MustCompile(`^[0-9a-f]+$`)
)

func randBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

func randHex(n int) string { return hex.EncodeToString(randBytes(n)) }

func newUUID() string {
	b := randBytes(16)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func x25519() (priv, pub string) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	e := base64.RawURLEncoding
	return e.EncodeToString(k.Bytes()), e.EncodeToString(k.PublicKey().Bytes())
}

func hashPassword(pass, salt string) string {
	k, err := pbkdf2.Key(sha256.New, pass, []byte(salt), 600000, 32)
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(k)
}

func (d *Data) SetPassword(p string) {
	d.PassSalt = randHex(16)
	d.PassHash = hashPassword(p, d.PassSalt)
}

func (d *Data) CheckPassword(p string) bool {
	return subtle.ConstantTimeCompare([]byte(hashPassword(p, d.PassSalt)), []byte(d.PassHash)) == 1
}

func (d *Data) RotateKeys() {
	d.RealityPriv, d.RealityPub = x25519()
	d.EncPriv, d.EncPub = x25519()
	d.ShortID = randHex(8)
	d.XHTTPPath = "/" + randHex(8)
	d.ReserveTail = randHex(8)
	// Undoing expert changes must not bring the old path back.
	if d.Before != nil {
		b := *d.Before
		b.XPath = d.XHTTPPath
		d.Before = &b
	}
}

func NewData(domain, password string) *Data {
	d := &Data{Version: 1, Domain: domain, PanelPath: randHex(12), Fingerprint: "firefox"}
	d.SetPassword(password)
	d.RotateKeys()
	d.fillReserve()
	return d
}

// Validate rejects values that could break the generated configs.
func (d *Data) Validate() error {
	if d.Version != 1 || !domainRe.MatchString(d.Domain) || !hexRe.MatchString(d.PanelPath) {
		return errors.New("invalid version, domain or panel path")
	}
	if d.PassHash == "" || d.RealityPriv == "" || d.EncPriv == "" || !hexRe.MatchString(d.ShortID) {
		return errors.New("missing keys")
	}
	if d.AWG != nil {
		if err := d.AWG.validate(); err != nil {
			return err
		}
		if from, to := d.hop(); d.AWG.Port == d.HyPort() || d.AWG.Port >= from && d.AWG.Port <= to {
			return errors.New("порт AmneziaWG пересекается с портами Hysteria")
		}
	}
	for _, x := range d.Devices {
		if x.Num < 0 || x.Num == 1 || x.Num > 254 {
			return errors.New("invalid device address")
		}
		if !hexRe.MatchString(x.ID) || !hexRe.MatchString(x.Token) || x.UUID == "" {
			return errors.New("invalid device")
		}
	}
	if err := d.validateSettings(); err != nil {
		return err
	}
	if d.TgWeb != "" || d.TgTLS != "" || d.TgIP != "" {
		c := *d
		if err := c.SetTelegram(d.TgWeb, d.TgTLS, d.TgIP); err != nil {
			return err
		}
	}
	return nil
}

// load reads the settings. A file damaged beyond reading, as after a power cut,
// is replaced by the copy made before the last change.
func decodeSettings(b []byte) (*Data, error) {
	d := &Data{}
	if err := json.Unmarshal(b, d); err != nil {
		return nil, err
	}
	return d, d.Validate()
}

func load(dir string) (*Data, error) {
	path := filepath.Join(dir, "data.json")
	b, err := os.ReadFile(path)
	confirm := os.IsNotExist(err) || json.Valid(b)
	if err == nil {
		var d *Data
		d, err = decodeSettings(b)
		if err == nil {
			return d, nil
		}
		if d != nil && d.Version > 1 {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	prev, readErr := os.ReadFile(path + ".prev")
	if readErr != nil {
		return nil, err
	}
	d, invalid := decodeSettings(prev)
	if invalid != nil {
		return nil, err
	}
	d.confirmRecovery = confirm
	log.Print("data.json отсутствует или повреждён, взята проверенная копия data.json.prev. Проверьте права доступа")
	return d, nil
}

// writeAtomic replaces a file so that after a power cut it holds either the old
// content or the new one.
func writeAtomic(path string, b []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	err = f.Chmod(mode)
	if err == nil {
		_, err = f.Write(b)
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	// The new name has to reach the disk too; not every file system lets us ask.
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		dir.Sync()
		dir.Close()
	}
	return nil
}

func save(dir string, d *Data) error {
	if err := stageSettings(dir, d); err != nil {
		return err
	}
	return commitSettings(dir)
}

func commitSettings(dir string) error {
	path := filepath.Join(dir, "data.json")
	if err := os.Rename(path+".tmp", path); err != nil {
		return err
	}
	if f, err := os.Open(dir); err == nil {
		f.Sync()
		f.Close()
	}
	return nil
}

func stageSettings(dir string, d *Data) error {
	b, _ := json.MarshalIndent(d, "", "  ")
	path := filepath.Join(dir, "data.json")
	// A damaged file must not take the place of a good copy.
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if _, valid := decodeSettings(old); valid == nil && !bytes.Equal(old, b) {
		if err := writeAtomic(path+".prev", old, 0o600); err != nil {
			return err
		}
	}
	return writeAtomic(path+".tmp", b, 0o600)
}

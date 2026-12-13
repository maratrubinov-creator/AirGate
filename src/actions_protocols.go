package main

// Buttons of the protocols tab.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func switchProtocol(p *post) error {
	name, on := p.field("p"), p.field("on")
	if !slices.Contains(protocols, name) || on != "1" && on != "0" {
		return nil
	}
	err := p.s.apply(func(d *Data) { d.SetProtocol(name, on == "1") })
	if err == nil && name == "awg" && p.s.data.AWG != nil {
		err = request(p.s.dir, "net")
	}
	return err
}

func installHysteria(p *post) error {
	if !p.confirmed() {
		return nil
	}
	if err := p.s.apply(func(d *Data) { d.SetProtocol("hy2", true) }); err != nil {
		return err
	}
	return p.s.install("hysteria", "install")
}

func installAWG(p *post) error {
	if !p.confirmed() {
		return nil
	}
	version := p.field("version")
	if version == "" {
		version = "3.1"
	}
	if err := p.s.apply(func(d *Data) { d.enableAWG(version) }); err != nil {
		return err
	}
	return p.s.install("awg", "install")
}

func setAWG(p *post) error {
	if p.s.data.AWG == nil {
		return nil
	}
	ports := func(d *Data) string { return fmt.Sprint(d.AWG.Port, d.AWG.MTU) }
	before := ports(p.s.data)
	number := func(k string) int { n, _ := strconv.Atoi(strings.TrimSpace(p.field(k))); return n }
	err := p.s.apply(func(d *Data) {
		a := *d.AWG
		version := p.field("version")
		changed := version != a.Version
		a.Port, a.MTU, a.Version = number("port"), number("mtu"), version
		a.DNS, a.I1 = strings.TrimSpace(p.field("dns")), strings.TrimSpace(p.field("i1"))
		if changed || p.field("shuffle") == "yes" {
			a.shuffle()
			d.Tune.AWGBase = nil
		}
		d.AWG = &a
	})
	if err == nil && ports(p.s.data) != before {
		err = request(p.s.dir, "net")
	}
	return err
}

func setHysteria(p *post) error {
	number := func(k string) int {
		v := strings.TrimSpace(p.field(k))
		if v == "" {
			return 0
		}
		n, e := strconv.Atoi(v)
		if e != nil {
			return -1
		}
		return n
	}
	ports := func(d *Data) string { return fmt.Sprint(d.HyPort(), d.HyHop) }
	before := ports(p.s.data)
	err := p.s.apply(func(d *Data) {
		d.HyUp, d.HyDown = number("up"), number("down")
		if d.HyPortSet = number("port"); d.HyPortSet == portPublic {
			d.HyPortSet = 0
		}
		d.HyHop = strings.TrimSpace(p.field("hop"))
		switch {
		case p.field("obfs") != "yes":
			d.HyObfs = ""
		case d.HyObfs == "":
			d.HyObfs = randHex(12)
		}
	})
	// New ports have to be opened and redirected by the root helper.
	if err == nil && ports(p.s.data) != before {
		err = request(p.s.dir, "net")
	}
	return err
}

func setXHTTP(p *post) error {
	mux, e := strconv.Atoi(p.field("mux"))
	if e != nil {
		mux = -1
	}
	return p.s.apply(func(d *Data) {
		d.XHTTPPath = strings.TrimSpace(p.field("path"))
		d.XMode, d.XMux = p.field("mode"), mux
	})
}

func setTelegram(p *post) error {
	var err error
	web, tls := strings.TrimSpace(p.field("web")), strings.TrimSpace(p.field("tls"))
	switch {
	case !p.confirmed():
	case p.field("do") == "off" && p.s.data.tgOn():
		err = p.s.install("telegram", "off")
	case p.field("do") == "on" && !p.s.data.tgOn():
		c := *p.s.data
		if err = c.SetTelegram(web, tls, "192.0.2.1"); err == nil {
			err = p.s.install("telegram", "on", web, tls)
		}
	}
	return err
}

func setFingerprint(p *post) error {
	f := p.field("fp")
	if !slices.Contains(fingerprints, f) {
		return nil
	}
	return p.s.apply(func(d *Data) { d.Fingerprint = f })
}

func rotateKeys(p *post) error {
	if !p.confirmed() {
		return nil
	}
	return p.s.apply((*Data).RotateKeys)
}

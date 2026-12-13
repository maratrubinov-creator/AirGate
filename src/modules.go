package main

// What the Server tab says about each part of the VPN server.

import (
	"os"
	"path/filepath"
)

type module struct {
	Name  string `json:"name"`
	Icon  string `json:"icon"`
	Note  string `json:"note"`
	State string `json:"state"` // ok, bad, off or absent
	Up    uint64 `json:"up"`    // seconds
	Mem   uint64 `json:"mem"`   // bytes; 0 when it is not known
}

func (d *Data) modules(st stats) []module {
	var list []module
	add := func(name, note, id string, installed, on, running bool) {
		m := module{Name: name, Icon: iconKind(name), Note: note, State: "bad"}
		u := st.units[id]
		switch {
		case !installed:
			m.State = "absent"
		case !on:
			m.State = "off"
		case running:
			m.State = "ok"
			m.Mem = u.Mem
			if u.Since > 0 && float64(st.Uptime) > u.Since {
				m.Up = uint64(float64(st.Uptime) - u.Since)
			}
		}
		list = append(list, m)
	}
	active := func(id string) bool { return st.units[id].Active }
	note := "VLESS XHTTP и Vision"
	if d.Paused { // it keeps running: the website and the panel are behind it
		note = "VPN выключен, держит сайт и панель"
	}
	add("Xray", note, "vpnpanel-xray", true, d.Paused || d.On("xhttp") || d.On("xhttptls") || d.On("vision"), active("vpnpanel-xray"))
	add("Hysteria 2", "UDP", "vpnpanel-hy2", hy2Ready(), d.On("hy2"), active("vpnpanel-hy2"))
	_, err := os.Stat(filepath.Join(sysNet, awgIface))
	add("AmneziaWG", "в ядре системы", "vpnpanel-awg", d.AWG != nil && awgReady(), d.On("awg"), err == nil)
	list[len(list)-1].Mem = 0 // the memory of the unit is only its helper script
	tg := d.tgOn()
	add("Прокси Telegram", "telemt", "vpnpanel-telemt", tg, d.On("tgweb") || d.On("tgtls"), active("vpnpanel-telemt"))
	web := webServer()
	if tg && web != "nginx" {
		add("nginx", "делит порт 443", "nginx", true, true, active("nginx"))
	}
	name := map[string]string{"caddy": "Caddy", "nginx": "Nginx"}[web]
	add("Веб-сервер", name+": сайт и подписки", web, true, true, active(web))
	list = append(list, module{Name: "Панель", Icon: "panel", Note: "эта страница", State: "ok", Up: st.PanelUp, Mem: st.PanelMem})
	return list
}

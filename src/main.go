package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
)

// say picks the language chosen in install.sh for what the commands print.
func say(ru, en string) string {
	if os.Getenv("UI_LANG") == "en" {
		return en
	}
	return ru
}

func main() {
	dir := os.Getenv("VPNPANEL_DIR")
	if dir == "" {
		dir = "/var/lib/vpnpanel"
	}
	if len(os.Args) < 2 {
		log.Fatal("usage: vpnpanel init DOMAIN | restore FILE | passwd | serve | selftest | info | render | telegram [WEB FAKETLS IP | off]")
	}
	cmd, arg := os.Args[1], ""
	if len(os.Args) > 2 {
		arg = os.Args[2]
	}
	if cmd == "version" { // for maintain.sh
		fmt.Println(release)
		return
	}
	check := func(err error) {
		if err != nil {
			log.Fatal(err)
		}
	}
	newPassword := func(d *Data) {
		p := randHex(10)
		d.SetPassword(p)
		fmt.Println(say("Пароль:", "Password:"), p)
	}
	switch cmd {
	case "init":
		if _, err := os.Stat(dir + "/data.json"); err == nil {
			log.Fatal(say("настройки уже есть", "settings already exist"))
		}
		d := NewData(arg, "")
		d.Devices = []Device{{ID: randHex(4), Name: say("Первое устройство", "First device"), UUID: newUUID(), Token: randHex(16)}}
		newPassword(d)
		check(d.Validate())
		check(render(dir, d))
		check(save(dir, d))
		fmt.Printf("%s https://%s/%s/\n", say("Адрес панели:", "Panel address:"), d.Domain, d.PanelPath)
	case "restore":
		b, err := os.ReadFile(arg)
		check(err)
		d := &Data{}
		check(json.Unmarshal(b, d))
		check(d.Validate())
		check(render(dir, d))
		check(save(dir, d))
		fmt.Printf("%s https://%s/%s/\n", say("Восстановлено. Пароль прежний.\nАдрес панели:", "Restored. The password is unchanged.\nPanel address:"), d.Domain, d.PanelPath)
	default:
		d, err := load(dir)
		check(err)
		switch cmd {
		case "passwd":
			newPassword(d)
			check(save(dir, d))
			fmt.Println("Перезапустите панель: systemctl restart vpnpanel")
		case "render":
			check(render(dir, d))
		case "telegram":
			switch {
			case len(os.Args) == 2:
				if d.tgOn() {
					fmt.Println(d.TgWeb, d.TgTLS, d.TgIP)
				}
				return
			case len(os.Args) == 3 && arg == "off":
				check(d.SetTelegram("", "", ""))
			case len(os.Args) == 5:
				if !d.tgOn() { // Fake TLS does not get through at present, so it starts switched off
					d.SetProtocol("tgtls", false)
				}
				check(d.SetTelegram(os.Args[2], os.Args[3], os.Args[4]))
			default:
				log.Fatal("usage: vpnpanel telegram [WEB FAKETLS IP | off]")
			}
			check(render(dir, d))
			check(save(dir, d))
		case "ports": // for the root helper: Hysteria port and hopping range
			from, to := d.hop()
			awg, mtu := 0, 0
			if d.AWG != nil && d.On("awg") {
				awg, mtu = d.AWG.Port, d.AWG.MTU
			}
			fmt.Println(d.HyPort(), from, to, awg, mtu)
		case "awgconf": // for the root helper
			os.Stdout.Write(awgServerConfig(d))
		case "info":
			fmt.Printf("%s https://%s/%s/\n", say("Адрес панели:", "Panel address:"), d.Domain, d.PanelPath)
		case "selftest":
			check(selftest(d))
		case "serve":
			s := &server{dir: dir, data: d, sessions: loadSessions(dir, d.PassSalt), mon: newMonitor()}
			go s.mon.run()
			s.traffic, s.clients = newTraffic(dir), newRegistry(dir)
			go s.count()
			go s.watchAWG()
			go s.watchOnline()
			go s.watchHealth()
			addr := "127.0.0.1:2096"
			hs := &http.Server{Addr: addr, Handler: s, ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout: 2 * time.Minute, WriteTimeout: 3 * time.Minute}
			log.Print("listening on ", addr)
			check(hs.ListenAndServe())
		default:
			log.Fatal("unknown command")
		}
	}
}

package main

// Buttons of the settings tab, and signing out.

import (
	"encoding/json"
	"errors"
	"net/http"
)

func maintenance(p *post) error {
	err := p.s.maintain(p.field("do"), p.field("sure"))
	// The overlay asks without leaving the page.
	if p.r.Header.Get("X-Panel") == "task" {
		p.answered = true
		if err != nil {
			http.Error(p.w, err.Error(), http.StatusConflict)
		} else {
			p.w.WriteHeader(http.StatusNoContent)
		}
		return nil
	}
	return err
}

func switchVPN(p *post) error {
	on := p.field("on")
	if !p.confirmed() || on != "1" && on != "0" {
		return nil
	}
	err := p.s.apply(func(d *Data) { d.Paused = on == "0" })
	if err == nil && p.s.data.AWG != nil && awgReady() {
		err = request(p.s.dir, "net")
	}
	return err
}

func changePassword(p *post) error {
	s := p.s
	// A refusal is shown in its own words, without "not applied".
	refuse := func(why string) error {
		p.answered = true
		s.main(p.w, p.r, p.sess, "settings", why)
		return nil
	}
	if s.knownBrowser(p.r) == "" && s.locked(clientIP(p.r)) {
		return refuse("Слишком много попыток. Подождите минуту.")
	}
	password := p.field("new")
	switch {
	case !s.data.CheckPassword(p.field("old")):
		if known := s.knownBrowser(p.r); known != "" {
			s.badFrom(known)
		} else {
			s.wrongPassword(clientIP(p.r))
		}
		return refuse("Текущий пароль неверный")
	case len([]rune(password)) < 10 || len(password) > 200:
		return refuse("Новый пароль: не короче 10 символов")
	case password != p.field("again"):
		return refuse("Новые пароли не совпадают")
	}
	delete(s.guesses, clientIP(p.r))
	next := *s.data
	next.SetPassword(password)
	if err := save(s.dir, &next); err != nil {
		return err
	}
	s.data = &next
	s.trust(p.w, p.r) // the old marks went with the old password
	// Everyone else has to sign in again.
	c, _ := p.r.Cookie("s")
	s.sessions = map[string]session{sid(c.Value): p.sess}
	s.keepSessions()
	p.goTo("settings?changed")
	return nil
}

func exportSettings(p *post) error {
	p.answered = true
	h := p.w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Content-Disposition", `attachment; filename="vpnpanel-backup.json"`)
	return json.NewEncoder(p.w).Encode(p.s.data)
}

func logout(p *post) error {
	if c, err := p.r.Cookie("s"); err == nil {
		delete(p.s.sessions, sid(c.Value))
		p.s.keepSessions()
	}
	return nil
}

// makeSwap asks the helper for a swap file of 1, 2 or 4 GiB.
func makeSwap(p *post) error {
	gb := p.field("gb")
	if !p.confirmed() || gb != "1" && gb != "2" && gb != "4" {
		return nil
	}
	if _, _, _, total := memory("/proc"); total > 0 {
		return errors.New("подкачка уже есть")
	}
	return request(p.s.dir, "swap", gb)
}

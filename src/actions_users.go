package main

// Buttons about users.

import (
	"errors"
	"slices"
	"strings"
)

func addUser(p *post) error {
	name := strings.TrimSpace(p.field("name"))
	if !validName(name) {
		return errors.New("введите имя от 1 до 40 символов без пробелов по краям")
	}
	// The window names the protocols that stay on; without it all of them do.
	var off []string
	if p.field("choose") == "yes" {
		for _, v := range userProtocols {
			if !slices.Contains(p.r.PostForm["p"], v) {
				off = append(off, v)
			}
		}
	}
	return p.s.apply(func(d *Data) {
		d.Devices = append(d.Devices, Device{ID: randHex(4), Name: name, UUID: newUUID(), Token: randHex(16), Off: off})
		if d.AWG != nil {
			d.numberDevices()
		}
	})
}

func renameUser(p *post) error {
	name := strings.TrimSpace(p.field("name"))
	if !validName(name) {
		return errors.New("введите имя от 1 до 40 символов без пробелов по краям")
	}
	err := p.s.rename(p.id, name)
	if err == nil && p.field("from") != "list" && p.knownUser() {
		p.goTo("user/" + p.id)
	}
	return err
}

func toggleUser(p *post) error {
	err := p.s.apply(func(d *Data) {
		for i := range d.Devices {
			if d.Devices[i].ID == p.id {
				v := p.field("on")
				d.Devices[i].Disabled = v == "0" || v == "" && !d.Devices[i].Disabled
				d.Devices[i].Cut = ""
			}
		}
	})
	// The switch on a user's own page returns there.
	if err == nil && p.field("back") == "user" && p.knownUser() {
		p.goTo("user/" + p.id)
	}
	return err
}

func deleteUser(p *post) error {
	if !p.confirmed() {
		return nil
	}
	err := p.s.apply(func(d *Data) {
		d.Devices = slices.DeleteFunc(d.Devices, func(x Device) bool { return x.ID == p.id })
	})
	if err == nil {
		p.s.clients.forget(p.id, "")
	}
	return err
}

func newLink(p *post) error {
	if !p.confirmed() || !p.knownUser() {
		return nil
	}
	keys := p.field("keys") == "yes"
	err := p.s.apply(func(d *Data) {
		for i := range d.Devices {
			if d.Devices[i].ID != p.id {
				continue
			}
			d.Devices[i].Token = randHex(16)
			// Every other secret of the user is derived from the UUID.
			if keys {
				d.Devices[i].UUID = newUUID()
			}
		}
	})
	if err == nil {
		// The list is made of those who used the old link.
		p.s.clients.forget(p.id, "")
		p.goTo("user/" + p.id)
	}
	return err
}

func userProtocol(p *post) error {
	if !p.knownUser() {
		return nil
	}
	if name, on := p.field("p"), p.field("on"); slices.Contains(userProtocols, name) && (on == "1" || on == "0") {
		if err := p.s.apply(func(d *Data) { d.SetUserProtocol(p.id, name, on == "1") }); err != nil {
			return err
		}
	}
	p.goTo("user/" + p.id)
	return nil
}

func forgetClient(p *post) error {
	if !p.knownUser() {
		return nil
	}
	if key := p.field("key"); key != "" {
		p.s.clients.forget(p.id, key)
	}
	p.goTo("user/" + p.id)
	return nil
}

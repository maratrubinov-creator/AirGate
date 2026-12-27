package main

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func manageUsers(p *post) error {
	s := p.s
	if len(s.queue.changes) != 0 {
		return errors.New("дождитесь применения переключателей")
	}
	op := p.field("op")
	group, note := strings.TrimSpace(p.field("group")), strings.TrimSpace(p.field("note"))
	if utf8.RuneCountInString(group) > 40 || utf8.RuneCountInString(note) > 500 {
		return errors.New("группа до 40 символов, заметка до 500")
	}
	selected := map[string]bool{}
	for _, id := range p.r.PostForm["id"] {
		selected[id] = true
	}
	var source Device
	count := 0
	for _, x := range s.data.Devices {
		if selected[x.ID] {
			count++
			source = x
		}
	}
	if count == 0 || count != len(selected) {
		return errors.New("обновите список и выберите пользователей")
	}
	day, amount := p.field("expires"), p.field("quota")
	quota, err := strconv.Atoi(amount)
	now := time.Now()
	today := now.In(s.data.zone()).Format(time.DateOnly)
	switch op {
	case "edit":
		if count != 1 {
			return errors.New("выберите одну карточку")
		}
		p.goTo("user/" + source.ID)
	case "copy":
		name := strings.TrimSpace(p.field("name"))
		if count != 1 || !validName(name) || !p.confirmed() {
			return errors.New("укажите имя и подтвердите создание копии")
		}
		if s.data.AWG != nil && len(s.data.Devices) >= 253 {
			return errors.New("нет свободного адреса AmneziaWG")
		}
		source.Name, source.ID, source.Token, source.UUID = name, randHex(4), randHex(16), newUUID()
		source.Num, source.Note, source.Cut, source.Disabled = 0, "", "", true
		p.goTo("user/" + source.ID)
		return s.apply(func(d *Data) {
			d.Devices = append(d.Devices, source)
			if d.AWG != nil {
				d.numberDevices()
			}
		})
	case "enable", "disable", "group", "limits":
		if !p.confirmed() {
			return errors.New("подтвердите массовое изменение")
		}
		if op == "limits" {
			if p.field("dateChange") == "" && p.field("quotaChange") == "" {
				return errors.New("отметьте изменяемые лимиты")
			}
			if _, e := time.Parse(time.DateOnly, day); p.field("dateChange") != "" && day != "" && e != nil {
				return errors.New("проверьте дату")
			}
			if p.field("quotaChange") != "" && amount != "" && (err != nil || quota < 0 || quota > 100000) {
				return errors.New("проверьте квоту")
			}
		}
	default:
		return errors.New("неизвестное действие")
	}
	return s.apply(func(d *Data) {
		for i := range d.Devices {
			x := &d.Devices[i]
			if !selected[x.ID] {
				continue
			}
			switch op {
			case "edit":
				x.Group, x.Note = group, note
			case "group":
				x.Group = group
			case "disable":
				x.Disabled, x.Cut = true, ""
			case "enable", "limits":
				if op == "limits" {
					if p.field("dateChange") != "" {
						x.Expires = day
					}
					if p.field("quotaChange") != "" {
						x.QuotaGB = quota
					}
					if x.Disabled && x.Cut == "" {
						continue
					}
				}
				x.Cut = limitHit(*x, s.traffic.get(x.ID, now), today)
				x.Disabled = x.Cut != ""
			}
		}
	})
}

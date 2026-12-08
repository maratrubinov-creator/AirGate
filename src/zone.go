package main

// The time zone in which the panel shows dates. It changes nothing on the
// server: logs and schedules stay in the time of the system.

import (
	"fmt"
	"slices"
	"time"
	_ "time/tzdata" // a trimmed server may come without the zone files
)

var zones = []struct{ ID, City string }{
	{"Europe/Kaliningrad", "Калининград"}, {"Europe/Moscow", "Москва"}, {"Europe/Samara", "Самара"},
	{"Asia/Yekaterinburg", "Екатеринбург"}, {"Asia/Omsk", "Омск"}, {"Asia/Krasnoyarsk", "Красноярск"},
	{"Asia/Irkutsk", "Иркутск"}, {"Asia/Yakutsk", "Якутск"}, {"Asia/Vladivostok", "Владивосток"},
	{"Asia/Magadan", "Магадан"}, {"Asia/Kamchatka", "Камчатка"},
	{"Europe/Minsk", "Минск"}, {"Europe/Kyiv", "Киев"}, {"Asia/Tbilisi", "Тбилиси"}, {"Asia/Yerevan", "Ереван"},
	{"Asia/Tashkent", "Ташкент"}, {"Asia/Almaty", "Алматы"}, {"Europe/Berlin", "Берлин"}, {"Asia/Dubai", "Дубай"},
	{"UTC", "Всемирное время"},
}

type zoneChoice struct {
	ID, Title string
	On        bool
}

func (d *Data) zone() *time.Location {
	if d.TimeZone != "" {
		if l, err := time.LoadLocation(d.TimeZone); err == nil {
			return l
		}
	}
	return time.Local
}

// offset writes the shift from UTC the way people name it: UTC+3, UTC+5:30.
func offset(t time.Time) string {
	_, s := t.Zone()
	sign := "+"
	if s < 0 {
		sign, s = "−", -s
	}
	if m := s % 3600 / 60; m != 0 {
		return fmt.Sprintf("UTC%s%d:%02d", sign, s/3600, m)
	}
	return fmt.Sprintf("UTC%s%d", sign, s/3600)
}

func (d *Data) zoneChoices(now time.Time) []zoneChoice {
	out := []zoneChoice{{"", "Как на сервере (" + offset(now.In(time.Local)) + ")", d.TimeZone == ""}}
	for _, z := range zones {
		if l, err := time.LoadLocation(z.ID); err == nil {
			out = append(out, zoneChoice{z.ID, z.City + " (" + offset(now.In(l)) + ")", d.TimeZone == z.ID})
		}
	}
	return out
}

// setTimeZone only saves: nothing of the VPN depends on it, so nothing restarts.
func setTimeZone(p *post) error {
	id := p.field("zone")
	known := slices.ContainsFunc(zones, func(z struct{ ID, City string }) bool { return z.ID == id })
	if id != "" && !known {
		return nil
	}
	next := *p.s.data
	next.TimeZone = id
	if err := save(p.s.dir, &next); err != nil {
		return err
	}
	p.s.data = &next
	return nil
}

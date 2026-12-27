package main

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (x Device) RefreshHours() int {
	if x.Refresh < 1 || x.Refresh > 168 {
		return 12
	}
	return x.Refresh
}

func (x Device) acceptsSubscription(now time.Time, zone *time.Location) bool {
	return !x.Disabled && !x.SubOff && (x.SubUntil == "" || now.In(zone).Format(time.DateOnly) <= x.SubUntil)
}

func subscriptionPolicy(p *post) error {
	title := strings.TrimSpace(p.field("title"))
	until := p.field("until")
	hours, err := strconv.Atoi(p.field("hours"))
	if !p.knownUser() || err != nil || hours < 1 || hours > 168 || len([]rune(title)) > 60 || strings.ContainsAny(title, "\r\n") {
		return errors.New("проверьте название и интервал от 1 до 168 часов")
	}
	if _, e := time.Parse(time.DateOnly, until); until != "" && e != nil {
		return errors.New("проверьте дату окончания выдачи")
	}
	next := *p.s.data
	next.Devices = slices.Clone(next.Devices)
	for i := range next.Devices {
		x := &next.Devices[i]
		if x.ID == p.id {
			x.SubTitle, x.SubUntil, x.Refresh, x.SubOff = title, until, hours, p.field("pause") == "yes"
		}
	}
	if err := save(p.s.dir, &next); err != nil {
		return err
	}
	p.s.data = &next
	p.goTo("user/" + p.id)
	return nil
}

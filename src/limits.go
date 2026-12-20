package main

// Limits of a user: the last day of access and the traffic of a month. The
// panel switches the user off when one is passed and back on when it no longer
// holds (a new month, a later day, a higher quota). A user switched off by hand
// is left alone.

import (
	"errors"
	"log"
	"regexp"
	"strconv"
	"time"
)

const gib = 1 << 30

var dayRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// limitHit says which limit the user has passed, empty if none.
func limitHit(x Device, u use, today string) string {
	switch {
	case x.Expires != "" && today > x.Expires:
		return "expired"
	case x.QuotaGB > 0 && u.MonthUp+u.MonthDown >= uint64(x.QuotaGB)*gib:
		return "quota"
	}
	return ""
}

// limitChange is what the limits ask for now; nil when nothing changes.
func (s *server) limitChange(now time.Time) func(*Data) {
	today := now.In(s.data.zone()).Format("2006-01-02")
	cut := map[string]string{}
	for _, x := range s.data.Devices {
		hit := limitHit(x, s.traffic.get(x.ID, now), today)
		switch {
		case hit != "" && !x.Disabled:
			cut[x.ID] = hit
		case hit == "" && x.Disabled && x.Cut != "":
			cut[x.ID] = ""
		}
	}
	if len(cut) == 0 {
		return nil
	}
	return func(d *Data) {
		for i := range d.Devices {
			if why, ok := cut[d.Devices[i].ID]; ok {
				d.Devices[i].Disabled, d.Devices[i].Cut = why != "", why
			}
		}
	}
}

func (s *server) watchLimits() {
	for range time.Tick(5 * time.Minute) {
		s.mu.Lock()
		if change := s.limitChange(time.Now()); change != nil {
			if err := s.apply(change); err != nil {
				log.Print("limits: ", err)
			}
		}
		s.mu.Unlock()
	}
}

// setLimits reads the form of a user: a day and a quota, both may be empty.
func setLimits(p *post) error {
	day, quota := p.field("expires"), 0
	if day != "" {
		if _, err := time.Parse("2006-01-02", day); err != nil || !dayRe.MatchString(day) {
			return errors.New("Дата должна быть вида ГГГГ-ММ-ДД")
		}
	}
	if q := p.field("quota"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || n < 0 || n > 100000 {
			return errors.New("Квота: целое число гигабайт от 0 до 100000")
		}
		quota = n
	}
	if !p.knownUser() {
		return errors.New("Нет такого пользователя")
	}
	err := p.s.apply(func(d *Data) {
		for i := range d.Devices {
			if d.Devices[i].ID == p.id {
				d.Devices[i].Expires, d.Devices[i].QuotaGB = day, quota
			}
		}
	})
	if err == nil {
		p.goTo("user/" + p.id)
		if change := p.s.limitChange(time.Now()); change != nil {
			err = p.s.apply(change)
		}
	}
	return err
}

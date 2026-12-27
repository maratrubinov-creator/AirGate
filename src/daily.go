package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"
)

// Snapshots hold traffic deltas and concurrent peaks, never client addresses.
type dayUsage struct {
	Up, Down uint64
	Peak     int
}

type ledger map[string]map[string]dayUsage

func (t *meter) loadDays(dir string) {
	t.dayFile = filepath.Join(dir, "daily.json")
	if b, err := os.ReadFile(t.dayFile); err == nil {
		if json.Unmarshal(b, &t.days) != nil {
			log.Print("история трафика повреждена")
			t.days = nil
		}
	}
	if t.days == nil {
		t.days = ledger{}
	}
}

func (t *meter) recordDay(now time.Time, changes delta, devices []Device, current map[string]online) {
	t.mu.Lock()
	defer t.mu.Unlock()
	date := now.Format(time.DateOnly)
	start := now.AddDate(0, 0, -29).Format(time.DateOnly)
	changed := false
	for k := range t.days {
		if k < start || k > date {
			delete(t.days, k)
			changed = true
		}
	}
	row := t.days[date]
	if row == nil {
		row = map[string]dayUsage{}
		t.days[date] = row
		changed = true
	}
	add := func(id string, up, down uint64, active int) {
		old := row[id]
		next := dayUsage{old.Up + up, old.Down + down, max(old.Peak, active)}
		if old != next {
			row[id] = next
			changed = true
		}
	}
	var up, down uint64
	var active int
	for _, x := range devices {
		v := changes[x.ID]
		n := 0
		if !x.Disabled {
			n = current[x.ID].Total()
		}
		add(x.ID, v[0], v[1], n)
		up, down, active = up+v[0], down+v[1], active+n
	}
	add("", up, down, active)
	if changed {
		b, _ := json.Marshal(t.days)
		if err := writeAtomic(t.dayFile, b, 0o600); err != nil {
			log.Print("не удалось сохранить статистику за день")
		}
	}
}

type dailyRow struct {
	Date, Up, Down string
	Peak           int
	Bytes          uint64
}

type historyView struct {
	Rows           []dailyRow
	Week, Total    string
	Maximum        uint64
	Peak, WeekPeak int
}

func (t *meter) history(now time.Time, id string) (out historyView) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	var month, week uint64
	for i := range 30 {
		date := now.AddDate(0, 0, -i)
		row := t.days[date.Format(time.DateOnly)]
		if row == nil {
			continue
		}
		d := row[id]
		total := d.Up + d.Down
		month += total
		out.Peak = max(out.Peak, d.Peak)
		if i < 7 {
			week += total
			out.WeekPeak = max(out.WeekPeak, d.Peak)
		}
		out.Maximum = max(out.Maximum, total, 1)
		out.Rows = append(out.Rows, dailyRow{date.Format("02.01"), size(d.Up), size(d.Down), d.Peak, total})
	}
	out.Total, out.Week = size(month), size(week)
	return
}

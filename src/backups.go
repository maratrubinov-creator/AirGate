package main

// Copies of the settings, made once a day and kept for a week. They stay on the
// server, next to the settings, and carry the same secrets: mode 0600.

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"sync"
	"time"
)

var backupWrites sync.Mutex

const (
	backupEvery = 24 * time.Hour
	backupKeep  = 7
)

// backupKeep is how many copies are kept: the setting, seven by default.
func (d *Data) backupKeep() int {
	if d.BackupKeep < 1 {
		return backupKeep
	}
	return d.BackupKeep
}

var backupKeeps = []int{3, 7, 14, 30}

var backupName = regexp.MustCompile(`^vpnpanel-\d{8}-\d{6}\.json$`)

func (s *server) backupDir() string { return filepath.Join(s.dir, "backups") }

// backupFiles lists the copies, the newest last.
func (s *server) backupFiles() []string {
	es, _ := os.ReadDir(s.backupDir())
	var names []string
	for _, e := range es {
		if !e.IsDir() && backupName.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

// backupNow writes a copy and drops the oldest ones.
func (s *server) backupNow(now time.Time) error {
	s.mu.Lock()
	b, err := json.Marshal(s.data)
	keep := s.data.backupKeep()
	s.mu.Unlock()
	backupWrites.Lock()
	defer backupWrites.Unlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.backupDir(), 0o700); err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(s.backupDir(), "vpnpanel-"+now.UTC().Format("20060102-150405")+".json"), b, 0o600); err != nil {
		return err
	}
	names := s.backupFiles()
	for len(names) > keep {
		os.Remove(filepath.Join(s.backupDir(), names[0]))
		names = names[1:]
	}
	return nil
}

// backupDue tells whether the newest copy is older than a day, or there is none.
func (s *server) backupDue(now time.Time) bool {
	names := s.backupFiles()
	if len(names) == 0 {
		return true
	}
	t, err := time.Parse("20060102-150405", names[len(names)-1][len("vpnpanel-"):len(names[len(names)-1])-len(".json")])
	return err != nil || now.Sub(t) >= backupEvery
}

func (s *server) watchBackups() {
	for {
		time.Sleep(time.Minute)
		s.mu.Lock()
		on := s.data.BackupOn
		s.mu.Unlock()
		if now := time.Now(); on && s.backupDue(now) {
			if err := s.backupNow(now); err != nil {
				log.Printf("backup: %v", err)
			}
		}
		time.Sleep(59 * time.Minute)
	}
}

// backupInfo says what is kept, for the settings page.
func (s *server) backupInfo() string {
	names := s.backupFiles()
	if len(names) == 0 {
		return ""
	}
	last := names[len(names)-1]
	t, err := time.Parse("20060102-150405", last[len("vpnpanel-"):len(last)-len(".json")])
	if err != nil {
		return ""
	}
	return strconv.Itoa(len(names)) + " шт., последняя " + t.In(s.data.zone()).Format("02.01.2006 15:04")
}

// exportLast sends the newest saved copy.
func exportLast(p *post) error {
	names := p.s.backupFiles()
	if len(names) == 0 {
		return errors.New("копий ещё нет")
	}
	b, err := os.ReadFile(filepath.Join(p.s.backupDir(), names[len(names)-1]))
	if err != nil {
		return err
	}
	p.answered = true
	h := p.w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Content-Disposition", `attachment; filename="`+names[len(names)-1]+`"`)
	_, err = p.w.Write(b)
	return err
}

// setBackups saves the choice: copies on or off, and how many to keep. Fewer to
// keep removes the oldest ones at once.
func setBackups(p *post) error {
	keep, err := strconv.Atoi(p.field("keep"))
	if err != nil || !slices.Contains(backupKeeps, keep) {
		return errors.New("число копий: 3, 7, 14 или 30")
	}
	on := p.field("on") == "yes"
	if err := p.s.apply(func(d *Data) { d.BackupOn, d.BackupKeep = on, keep }); err != nil {
		return err
	}
	backupWrites.Lock()
	defer backupWrites.Unlock()
	names := p.s.backupFiles()
	for len(names) > keep {
		os.Remove(filepath.Join(p.s.backupDir(), names[0]))
		names = names[1:]
	}
	return nil
}

// backupNowPress makes a copy at once, whatever the schedule says.
func backupNowPress(p *post) error {
	// POST holds mu. backupNow takes its own snapshot and writes outside mu.
	p.s.mu.Unlock()
	defer p.s.mu.Lock()
	return p.s.backupNow(time.Now())
}

// deleteBackups removes every saved copy.
func deleteBackups(p *post) error {
	if !p.confirmed() {
		return nil
	}
	backupWrites.Lock()
	defer backupWrites.Unlock()
	for _, n := range p.s.backupFiles() {
		if err := os.Remove(filepath.Join(p.s.backupDir(), n)); err != nil {
			return err
		}
	}
	return nil
}

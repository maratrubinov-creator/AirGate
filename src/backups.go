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
	"sort"
	"strconv"
	"time"
)

const (
	backupEvery = 24 * time.Hour
	backupKeep  = 7
)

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
	s.mu.Unlock()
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
	for len(names) > backupKeep {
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
		if now := time.Now(); s.backupDue(now) {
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

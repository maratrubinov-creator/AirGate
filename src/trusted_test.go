package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Strangers' guesses do not lock the owner's browser out, and the mark alone
// opens nothing.
func TestKnownBrowserSignsInDuringALock(t *testing.T) {
	dir := t.TempDir()
	d := NewData("vpn.example.com", "right-password")
	s := &server{dir: dir, data: d, sessions: map[string]session{}, mon: newMonitor(), traffic: newTraffic(dir), clients: newRegistry(dir)}
	login := func(password string, mark *http.Cookie) *http.Response {
		r := httptest.NewRequest("POST", s.base()+"login", strings.NewReader(url.Values{"password": {password}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if mark != nil {
			r.AddCookie(mark)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Result()
	}
	cookie := func(res *http.Response, name string) *http.Cookie {
		for _, c := range res.Cookies() {
			if c.Name == name {
				return c
			}
		}
		return nil
	}
	mark := cookie(login("right-password", nil), "d")
	if mark == nil {
		t.Fatal("no mark after signing in")
	}
	for range 5 {
		login("wrong", nil)
	}
	if !s.locked("192.0.2.1") {
		t.Fatal("five guesses must lock")
	}
	if cookie(login("right-password", nil), "s") != nil {
		t.Fatal("a stranger must wait")
	}
	if cookie(login("wrong", mark), "s") != nil {
		t.Fatal("the mark is not a password")
	}
	if cookie(login("right-password", mark), "s") == nil {
		t.Fatal("the known browser is locked out")
	}
	s.lockIP("192.0.2.1")
	for range trustFails {
		login("wrong", mark)
	}
	if cookie(login("right-password", mark), "s") != nil {
		t.Fatal("a mark that guesses must be forgotten")
	}
	// A new password forgets every browser.
	s.unlockAll()
	mark = cookie(login("right-password", nil), "d")
	s.data.SetPassword("another-password")
	s.lockIP("192.0.2.1")
	if cookie(login("another-password", mark), "s") != nil {
		t.Fatal("the mark outlived the password")
	}
}

func TestTrustedParallel(t *testing.T) {
	dir := t.TempDir()
	s := &server{dir: dir, data: NewData("vpn.example.com", "pw"), sessions: map[string]session{}}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.trust(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil))
		}()
	}
	wg.Wait()
	if n := len(s.trusted().Browsers); n != 8 {
		t.Fatalf("remembered %d browsers of 8", n)
	}
}

func TestLockIsPerAddress(t *testing.T) {
	s := &server{dir: t.TempDir(), data: NewData("vpn.example.com", "pw"), sessions: map[string]session{}}
	for range ipFails {
		s.wrongPassword("198.51.100.7")
	}
	if !s.locked("198.51.100.7") {
		t.Fatal("five guesses must lock their address")
	}
	if s.locked("198.51.100.8") {
		t.Fatal("another address must not wait")
	}
	for i := range allFails {
		s.wrongPassword("203.0.113." + string(rune('a'+i%20)))
	}
	if !s.locked("198.51.100.8") {
		t.Fatal("a flood from everywhere must close the door for strangers")
	}
}

func TestClientAddress(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:5000"
	r.Header.Set("X-Forwarded-For", "198.51.100.9")
	if got := clientIP(r); got != "198.51.100.9" {
		t.Fatalf("behind nginx got %q", got)
	}
	r.RemoteAddr = "203.0.113.5:5000"
	if got := clientIP(r); got != "203.0.113.5" {
		t.Fatalf("a header from outside must be ignored, got %q", got)
	}
}

func TestBackupsAreKeptAWeek(t *testing.T) {
	s := &server{dir: t.TempDir(), data: NewData("vpn.example.com", "pw"), sessions: map[string]session{}}
	if !s.backupDue(time.Now()) {
		t.Fatal("no copy yet, one is due")
	}
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i := range 10 {
		if err := s.backupNow(now.AddDate(0, 0, i)); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(s.backupFiles()); n != backupKeep {
		t.Fatalf("%d copies kept, want %d", n, backupKeep)
	}
	last := now.AddDate(0, 0, 9)
	if s.backupDue(last.Add(time.Hour)) || !s.backupDue(last.Add(25*time.Hour)) {
		t.Fatal("a copy is due after a day, not before")
	}
	if s.backupInfo() == "" {
		t.Fatal("the page must say what is kept")
	}
	fi, _ := os.Stat(filepath.Join(s.backupDir(), s.backupFiles()[0]))
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("copy mode %v", fi.Mode().Perm())
	}
}

func TestBackupSettings(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/xray", []byte("#!/bin/sh\nexit 0\n"), 0o755)
	t.Setenv("XRAY_BIN", dir+"/xray")
	certDir = dir
	s := &server{dir: dir, data: NewData("vpn.example.com", "pw"), sessions: map[string]session{}}
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i := range 6 {
		s.backupNow(now.AddDate(0, 0, i))
	}
	press := func(form string) error {
		r := httptest.NewRequest("POST", "/", strings.NewReader(form))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return setBackups(&post{s: s, w: httptest.NewRecorder(), r: r})
	}
	if err := press("keep=3"); err != nil {
		t.Fatal(err)
	}
	if n := len(s.backupFiles()); n != 3 || !s.data.BackupOff || s.data.BackupKeep != 3 {
		t.Fatalf("%d copies, off=%v keep=%d", n, s.data.BackupOff, s.data.BackupKeep)
	}
	if press("keep=5") == nil {
		t.Fatal("only listed numbers are allowed")
	}
	if err := press("on=yes&keep=14"); err != nil || s.data.BackupOff || s.data.backupKeep() != 14 {
		t.Fatal("copies must come back on")
	}
	r := httptest.NewRequest("POST", "/", strings.NewReader("sure=yes"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := deleteBackups(&post{s: s, w: httptest.NewRecorder(), r: r}); err != nil || len(s.backupFiles()) != 0 {
		t.Fatal("the copies must be gone")
	}
}

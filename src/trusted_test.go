package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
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
	if time.Now().After(s.blocked) {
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
	s.blocked = time.Now().Add(time.Minute)
	for range trustFails {
		login("wrong", mark)
	}
	if cookie(login("right-password", mark), "s") != nil {
		t.Fatal("a mark that guesses must be forgotten")
	}
	// A new password forgets every browser.
	s.blocked = time.Time{}
	mark = cookie(login("right-password", nil), "d")
	s.data.SetPassword("another-password")
	s.blocked = time.Now().Add(time.Minute)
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

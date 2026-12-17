package main

// Five wrong passwords close the door for a minute. A browser that has signed in
// before keeps a mark of its own and may still try, so that a stranger's guesses
// do not lock the owner out. The mark gives no way in: the password is needed.

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// trustMu makes reading and rewriting the file one step.
var trustMu sync.Mutex

const (
	trustLife  = 365 * 24 * time.Hour
	trustLimit = 10 // browsers remembered
	trustFails = 5  // wrong passwords before a browser is forgotten
)

type trustedBrowser struct {
	Expires time.Time `json:"expires"`
	Fails   int       `json:"fails,omitempty"`
}

// The file keeps no cookie, only its hash, and is dropped with the password.
type trustedFile struct {
	Salt     string                    `json:"salt"`
	Browsers map[string]trustedBrowser `json:"browsers"`
}

func (s *server) trusted() trustedFile {
	var f trustedFile
	b, err := os.ReadFile(filepath.Join(s.dir, "trusted.json"))
	if err != nil || json.Unmarshal(b, &f) != nil || f.Salt != s.data.PassSalt || f.Browsers == nil {
		f = trustedFile{s.data.PassSalt, map[string]trustedBrowser{}}
	}
	return f
}

func (s *server) keepTrusted(f trustedFile) {
	b, _ := json.Marshal(f)
	if err := writeAtomic(filepath.Join(s.dir, "trusted.json"), b, 0o600); err != nil {
		log.Print(err)
	}
}

// knownBrowser is the name of the mark the request carries, empty without one.
func (s *server) knownBrowser(r *http.Request) string {
	c, err := r.Cookie("d")
	if err != nil {
		return ""
	}
	if x, ok := s.trusted().Browsers[sid(c.Value)]; !ok || time.Now().After(x.Expires) {
		return ""
	}
	return sid(c.Value)
}

// badFrom counts a wrong password of a known browser.
func (s *server) badFrom(id string) {
	trustMu.Lock()
	defer trustMu.Unlock()
	f := s.trusted()
	x := f.Browsers[id]
	if x.Fails++; x.Fails >= trustFails {
		delete(f.Browsers, id)
	} else {
		f.Browsers[id] = x
	}
	s.keepTrusted(f)
}

// trust remembers the browser that has just given the right password.
func (s *server) trust(w http.ResponseWriter, r *http.Request) {
	trustMu.Lock()
	defer trustMu.Unlock()
	f := s.trusted()
	value := ""
	if c, err := r.Cookie("d"); err == nil {
		if _, ok := f.Browsers[sid(c.Value)]; ok {
			value = c.Value
		}
	}
	if value == "" {
		value = randHex(32)
	}
	f.Browsers[sid(value)] = trustedBrowser{Expires: time.Now().Add(trustLife)}
	for len(f.Browsers) > trustLimit {
		oldest := ""
		for id, x := range f.Browsers {
			if oldest == "" || x.Expires.Before(f.Browsers[oldest].Expires) {
				oldest = id
			}
		}
		delete(f.Browsers, oldest)
	}
	s.keepTrusted(f)
	http.SetCookie(w, &http.Cookie{Name: "d", Value: value, Path: s.base(), MaxAge: int(trustLife / time.Second), HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
}

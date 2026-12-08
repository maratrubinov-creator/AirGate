package main

// Sign-ins outlive a restart of the panel, so that an update does not ask for the
// password again and again. The file keeps no cookie, only its hash, and is
// dropped when the password it was made under is no longer the same.

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

const sessionLife = 12 * time.Hour

type session struct {
	csrf    string
	expires time.Time
}

type savedSession struct {
	CSRF    string    `json:"csrf"`
	Expires time.Time `json:"expires"`
}

type savedSessions struct {
	Salt     string                  `json:"salt"` // of the password
	Sessions map[string]savedSession `json:"sessions"`
}

// sid is the name a cookie is known by on the server.
func sid(cookie string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(cookie))) }

func loadSessions(dir, salt string) map[string]session {
	out := map[string]session{}
	var f savedSessions
	b, err := os.ReadFile(filepath.Join(dir, "sessions.json"))
	if err != nil || json.Unmarshal(b, &f) != nil || f.Salt != salt {
		return out
	}
	for id, x := range f.Sessions {
		if time.Now().Before(x.Expires) {
			out[id] = session{x.CSRF, x.Expires}
		}
	}
	return out
}

// keepSessions writes them down; the panel lock must be held. A failure only
// means signing in again after the next restart.
func (s *server) keepSessions() {
	f := savedSessions{s.data.PassSalt, map[string]savedSession{}}
	for id, x := range s.sessions {
		if time.Now().Before(x.expires) {
			f.Sessions[id] = savedSession{x.csrf, x.expires}
		}
	}
	b, _ := json.Marshal(f)
	if err := writeAtomic(filepath.Join(s.dir, "sessions.json"), b, 0o600); err != nil {
		log.Print(err)
	}
}

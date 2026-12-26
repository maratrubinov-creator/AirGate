package main

// Devices of a user, as far as they can be told apart: each one that downloads the
// subscription is remembered by what its app says about itself. Some apps send a
// hardware ID; without it two equal phones with the same app look like one.

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	maxClients  = 20
	clientEvery = 10 * time.Minute // how often "last seen" is written to disk
)

type client struct {
	Key   string    `json:"key"`
	App   string    `json:"app"`
	OS    string    `json:"os,omitempty"`
	Model string    `json:"model,omitempty"`
	HWID  bool      `json:"hwid,omitempty"`
	First time.Time `json:"first"`
	Last  time.Time `json:"last"`
}

type registry struct {
	mu   sync.Mutex
	path string
	list map[string][]client // user id -> devices
}

func newRegistry(dir string) *registry {
	g := &registry{path: filepath.Join(dir, "clients.json"), list: map[string][]client{}}
	if b, err := os.ReadFile(g.path); err == nil {
		if json.Unmarshal(b, &g.list) != nil || g.list == nil {
			g.list = map[string][]client{}
		}
	}
	return g
}

// clean keeps a header value short and printable.
func clean(s string) string {
	r := []rune(strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsPrint(c) {
			return c
		}
		return -1
	}, strings.ToValidUTF8(s, ""))))
	return string(r[:min(len(r), 48)])
}

// describe reads what a subscription request says about the app. Browsers that
// merely open the link are not devices.
func describe(h http.Header) (client, bool) {
	app, rest, _ := strings.Cut(h.Get("User-Agent"), "/")
	app, _, _ = strings.Cut(app, " ")
	hwid := strings.TrimSpace(h.Get("X-Hwid"))
	if app == "Mozilla" && hwid == "" {
		return client{}, false
	}
	version, _, _ := strings.Cut(rest, "/")
	version, _, _ = strings.Cut(version, " ")
	c := client{App: clean(app), OS: clean(h.Get("X-Device-Os") + " " + h.Get("X-Ver-Os")), Model: clean(h.Get("X-Device-Model")), HWID: hwid != ""}
	if c.App == "" {
		c.App = "приложение без названия"
	}
	// The app version is left out of the key, so an update is not a new device.
	id := c.App + "\x00" + h.Get("X-Device-Os") + "\x00" + c.Model
	if hwid != "" {
		id = "hwid\x00" + hwid
	}
	c.Key = fmt.Sprintf("%x", sha256.Sum256([]byte(id)))[:16]
	if v := clean(version); v != "" {
		c.App += " " + v
	}
	return c, true
}

func (g *registry) save() {
	b, _ := json.Marshal(g.list)
	writeAtomic(g.path, b, 0o600)
}

func (g *registry) seen(user string, h http.Header, now time.Time) {
	c, ok := describe(h)
	if g == nil || !ok {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	l := g.list[user]
	if i := slices.IndexFunc(l, func(x client) bool { return x.Key == c.Key }); i >= 0 {
		old := l[i]
		c.First, c.Last = old.First, now
		if c.App == old.App && c.OS == old.OS && c.Model == old.Model && now.Sub(old.Last) < clientEvery {
			return
		}
		l[i] = c
	} else {
		c.First, c.Last = now, now
		if len(l) >= maxClients {
			oldest := 0
			for i := range l {
				if l[i].Last.Before(l[oldest].Last) {
					oldest = i
				}
			}
			l = slices.Delete(l, oldest, oldest+1)
		}
		l = append(l, c)
	}
	g.list[user] = l
	g.save()
}

// of returns the devices of a user, the most recent first.
func (g *registry) of(user string) []client {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	l := slices.Clone(g.list[user])
	slices.SortStableFunc(l, func(a, b client) int { return b.Last.Compare(a.Last) })
	return l
}

// forget removes one device, or all of them when key is empty.
func (g *registry) forget(user, key string) {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if key == "" {
		delete(g.list, user)
	} else {
		g.list[user] = slices.DeleteFunc(g.list[user], func(c client) bool { return c.Key == key })
	}
	g.save()
}

func (g *registry) count(user string) int {
	if g == nil {
		return 0
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.list[user])
}

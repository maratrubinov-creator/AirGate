package main

// Switches answer at once and are applied a moment later. Applying restarts Xray,
// which also carries the owner's connection to the panel, so the answer has to
// leave first. Several quick switches are applied together, with one restart.

import (
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"time"
)

var applyDelay = 600 * time.Millisecond

type switchResult struct {
	id     string
	failed bool
}

type queue struct {
	batch   string
	results []switchResult
	changes []func(*Data)
	net     bool // ports changed, the root helper has to open them
	timer   *time.Timer
	failed  string // reported to the page once
}

// switchChange reads a switch from a form. Nil means the request makes no sense.
func (s *server) switchChange(path string, r *http.Request) (change func(*Data), net bool) {
	id, p, v := r.PostFormValue("id"), r.PostFormValue("p"), r.PostFormValue("on")
	if v != "1" && v != "0" {
		return nil, false
	}
	on := v == "1"
	known := slices.ContainsFunc(s.data.Devices, func(x Device) bool { return x.ID == id })
	switch {
	case path == "toggle" && known:
		return func(d *Data) {
			for i := range d.Devices {
				if d.Devices[i].ID == id {
					d.Devices[i].Disabled = !on
					d.Devices[i].Cut = ""
				}
			}
		}, false
	case path == "userproto" && known && slices.Contains(userProtocols, p):
		return func(d *Data) { d.SetUserProtocol(id, p, on) }, false
	case path == "protocol" && slices.Contains(protocols, p):
		return func(d *Data) { d.SetProtocol(p, on) }, p == "awg" && s.data.AWG != nil
	}
	return nil, false
}

// planned is the data as it will be once the queued changes are applied.
func (s *server) planned() *Data {
	b, _ := json.Marshal(s.data)
	next := &Data{}
	json.Unmarshal(b, next)
	for _, change := range s.queue.changes {
		change(next)
	}
	return next
}

// later queues a change; the panel lock must be held.
func (s *server) later(change func(*Data), net bool) {
	if len(s.queue.changes) == 0 {
		s.queue.batch = randHex(12)
	}
	s.queue.changes = append(s.queue.changes, change)
	s.queue.net = s.queue.net || net
	if s.queue.timer == nil {
		s.queue.timer = time.AfterFunc(applyDelay, s.applyQueued)
	} else {
		s.queue.timer.Reset(applyDelay)
	}
}

func (s *server) applyQueued() {
	s.mu.Lock()
	defer s.mu.Unlock()
	changes, net := s.queue.changes, s.queue.net
	if len(changes) == 0 {
		return
	}
	s.queue.changes, s.queue.net = nil, false
	err := s.applyWith(func(d *Data) {
		for _, change := range changes {
			change(d)
		}
	}, networkJob(net))
	s.queue.results = append(s.queue.results, switchResult{s.queue.batch, err != nil})
	if len(s.queue.results) > 64 {
		s.queue.results = s.queue.results[1:]
	}
	s.queue.batch = ""
	s.events.add("Применение переключателей", err != nil)
	if err != nil {
		log.Print(err)
		s.queue.failed = "Не применено: " + err.Error()
	}
}

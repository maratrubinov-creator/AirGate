package main

// The buttons of the panel. Each has one entry in the table below, and the tab
// it belongs to is written only there.

import (
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
)

// post is one press of a button.
type post struct {
	s        *server
	w        http.ResponseWriter
	r        *http.Request
	sess     session
	id       string  // the user it is about, if any
	to       *string // where to go instead of the tab of the action
	answered bool    // the action has written the response itself
}

func (p *post) field(name string) string { return p.r.PostFormValue(name) }
func (p *post) confirmed() bool          { return p.field("sure") == "yes" }
func (p *post) goTo(path string)         { p.to = &path }
func (p *post) knownUser() bool {
	return slices.ContainsFunc(p.s.data.Devices, func(x Device) bool { return x.ID == p.id })
}

type action struct {
	tab string // where it returns, and where its failure is shown
	run func(*post) error
}

var actions = map[string]action{
	"subscription": {"users", subscriptionPolicy},

	"alerts":    {"settings", setAlerts},
	"manage":    {"users", manageUsers},
	"add":       {"users", addUser},
	"rename":    {"users", renameUser},
	"toggle":    {"users", toggleUser},
	"delete":    {"users", deleteUser},
	"newlink":   {"users", newLink},
	"userproto": {"users", userProtocol},
	"forget":    {"users", forgetClient},
	"limits":    {"users", setLimits},
	"swap":      {"settings", makeSwap},

	"protocol":    {"protocols", switchProtocol},
	"hyinstall":   {"protocols", installHysteria},
	"hysteria":    {"protocols", setHysteria},
	"awginstall":  {"protocols", installAWG},
	"awg":         {"protocols", setAWG},
	"xhttp":       {"protocols", setXHTTP},
	"telegram":    {"protocols", setTelegram},
	"fingerprint": {"protocols", setFingerprint},
	"rotate":      {"protocols", rotateKeys},
	"tunexhttp":   {"protocols", tuneXHTTP},
	"tunevision":  {"protocols", tuneVision},
	"tunetls":     {"protocols", tuneTLS},
	"tunehy2":     {"protocols", tuneHysteria},
	"tuneawg":     {"protocols", tuneAWG},

	"sitebuild":   {"site", buildOwnSite},
	"sitepreview": {"site", previewSite},
	"siteupload":  {"site", uploadSite},
	"siterestore": {"site", restoreSite},
	"restartweb":  {"site", restartWeb},

	"maintain":   {"settings", maintenance},
	"vpn":        {"settings", switchVPN},
	"password":   {"settings", changePassword},
	"export":     {"settings", exportSettings},
	"exportlast": {"settings", exportLast},
	"backupset":  {"settings", setBackups},
	"backupnow":  {"settings", backupNowPress},
	"backupdel":  {"settings", deleteBackups},
	"density":    {"settings", setDensity},
	"timezone":   {"settings", setTimeZone},
	"expert":     {"settings", expertMode},

	"logout": {"", logout},
}

// press runs one action and leads the browser on.
func (s *server) press(w http.ResponseWriter, r *http.Request, sess session, path string) {
	// A switch on the page asks to be applied without reloading it.
	if r.Header.Get("X-Panel") == "bg" {
		change, net := s.switchChange(path, r)
		if change == nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		s.later(change, net)
		w.Header().Set("X-Panel-Batch", s.queue.batch)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	a, ok := actions[path]
	if !ok {
		http.Redirect(w, r, s.base(), http.StatusSeeOther)
		return
	}
	p := &post{s: s, w: w, r: r, sess: sess, id: r.PostFormValue("id")}
	err := a.run(p)
	if name := eventNames[path]; name != "" && (!p.answered || err != nil) {
		s.events.add(name, err != nil)
	}
	switch {
	case p.answered:
	case err != nil:
		log.Print(err)
		s.main(w, r, sess, a.tab, "Не применено: "+err.Error())
	default:
		to := a.tab
		var query []string
		if parts := partsOf(to); parts != nil {
			if part := partOfAction(path, r); part != "" && part != parts[0].ID {
				query = append(query, "part="+part)
			}
		}
		if to == "site" {
			query = append(query, "done")
		}
		if len(query) > 0 {
			to += "?" + strings.Join(query, "&")
		}
		if p.to != nil {
			to = *p.to
		}
		http.Redirect(w, r, s.base()+to, http.StatusSeeOther)
	}
}

func setDensity(p *post) error {
	on := p.field("on")
	if on != "0" && on != "1" {
		return errors.New("неверное значение плотности")
	}
	next := *p.s.data
	next.Compact = on == "1"
	if next.Compact == p.s.data.Compact {
		return nil
	}
	// A display preference needs no VPN reconfiguration.
	if err := save(p.s.dir, &next); err != nil {
		return err
	}
	p.s.data = &next
	return nil
}

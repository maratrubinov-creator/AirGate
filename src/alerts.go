package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type alertConfig struct {
	Token, Chat string
	Enabled     bool
}

type alertView struct {
	Saved, Enabled bool
	Chat           string
}

var botKey = regexp.MustCompile(`^[0-9]{4,20}:[A-Za-z0-9_-]{20,128}$`)
var botRoom = regexp.MustCompile(`^-?[1-9][0-9]{0,18}$`)

func readAlerts(dir string) alertConfig {
	var c alertConfig
	b, err := os.ReadFile(filepath.Join(dir, "notify.json"))
	if err != nil || json.Unmarshal(b, &c) != nil || !botKey.MatchString(c.Token) || !botRoom.MatchString(c.Chat) {
		return alertConfig{}
	}
	return c
}

func deliver(c alertConfig, message string, transport http.RoundTripper) error {
	client := &http.Client{Timeout: 8 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	failed := errors.New("Telegram не подтвердил отправку. Проверьте токен, ID чата и доступ бота")
	r, err := client.PostForm("https://api.telegram.org/bot"+c.Token+"/sendMessage", url.Values{"chat_id": {c.Chat}, "text": {"AirGate · " + message}})
	if err != nil {
		return failed
	}
	defer r.Body.Close()
	var result struct{ OK bool }
	if r.StatusCode != 200 || json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&result) != nil || !result.OK {
		return failed
	}
	return nil
}

func setAlerts(p *post) error {
	path := filepath.Join(p.s.dir, "notify.json")
	c := readAlerts(p.s.dir)
	switch p.field("mode") {
	case "remove":
		if !p.confirmed() {
			return errors.New("подтвердите удаление токена")
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	case "test":
		if c.Token == "" {
			return errors.New("сначала сохраните настройки")
		}
		p.s.mu.Unlock()
		err := deliver(c, "Проверка уведомлений", nil)
		p.s.mu.Lock()
		if err == nil {
			p.goTo("settings?part=alerts&sent=1")
		}
		return err
	case "save":
		if token := strings.TrimSpace(p.field("token")); token != "" {
			c.Token = token
		}
		c.Chat = strings.TrimSpace(p.field("chat"))
		c.Enabled = p.field("enabled") == "yes"
		if !botKey.MatchString(c.Token) || !botRoom.MatchString(c.Chat) {
			return errors.New("укажите токен бота и числовой ID чата")
		}
		data, _ := json.Marshal(c)
		return writeAtomic(path, data, 0o600)
	default:
		return errors.New("неизвестное действие")
	}
}

func alertSummary(checks []diagnostic) string {
	var problems []string
	for _, c := range checks {
		if c.Failed {
			problems = append(problems, c.Label)
		}
	}
	return strings.Join(problems, ", ")
}

func (s *server) watchAlerts() {
	var previous alertConfig
	var sent, last string
	for range time.Tick(time.Minute) {
		c := readAlerts(s.dir)
		if c != previous {
			previous, sent, last = c, "", ""
		}
		if !c.Enabled {
			continue
		}
		s.mu.Lock()
		v := s.readView("settings")
		s.mu.Unlock()
		current := alertSummary(v.diagnose())
		stable := current == last
		last = current
		if !stable || sent == current {
			continue
		}
		message := "Требуется проверка · " + current
		if current == "" {
			message = "Проблемы устранены"
		}
		if c != readAlerts(s.dir) {
			continue
		}
		err := deliver(c, message, nil)
		s.events.add("Доставка уведомления", err != nil)
		if err == nil {
			sent = current
		}
	}
}

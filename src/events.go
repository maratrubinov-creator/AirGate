package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type panelEvent struct {
	At      time.Time
	Message string
	Failed  bool
}

type eventBook struct {
	mu    sync.Mutex
	path  string
	items []panelEvent
}

func openEvents(dir string) *eventBook {
	b := &eventBook{path: filepath.Join(dir, "events.json")}
	if data, err := os.ReadFile(b.path); err == nil {
		if json.Unmarshal(data, &b.items) != nil {
			b.items = nil
		}
	}
	return b
}

// Never include form values, device names, raw errors or connection links.
func (b *eventBook) add(message string, failed bool) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.items = append(b.items, panelEvent{time.Now(), message, failed})
	if len(b.items) > 200 {
		b.items = slices.Clone(b.items[len(b.items)-200:])
	}
	data, _ := json.Marshal(b.items)
	if err := writeAtomic(b.path, data, 0o600); err != nil {
		log.Print("журнал событий недоступен")
	}
}

func (b *eventBook) list(zone *time.Location) []panelEvent {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	out := slices.Clone(b.items)
	b.mu.Unlock()
	slices.Reverse(out)
	for i := range out {
		out[i].At = out[i].At.In(zone)
	}
	return out
}

var eventNames = map[string]string{
	"subscription": "Выдача подписки",
	"add":          "Добавление пользователя", "delete": "Удаление пользователя",
	"rename": "Изменение имени", "manage": "Управление пользователями",
	"limits": "Лимиты", "newlink": "Замена ссылки",
	"backupnow": "Ручная копия", "backupset": "Настройки копирования",
	"backupdel": "Удаление копий", "password": "Изменение пароля",
	"maintain": "Запрос обслуживания", "vpn": "Состояние VPN",
	"siteupload": "Загрузка сайта", "siterestore": "Восстановление сайта",
	"sitebuild": "Генерация сайта", "density": "Плотность интерфейса",
}

type diagnostic struct {
	Label, Detail string
	Failed        bool
}

func (s *server) diagnose() []diagnostic {
	var out []diagnostic
	add := func(label, detail string, failed bool) {
		out = append(out, diagnostic{label, detail, failed})
	}
	if b, err := os.ReadFile(filepath.Join(s.dir, "data.json")); err != nil {
		add("Настройки", "Нет доступа к файлу", true)
	} else if _, err := decodeSettings(b); err != nil {
		add("Настройки", "Ошибка проверки файла", true)
	} else {
		add("Настройки", "Файл доступен и прошёл проверку", false)
	}
	if s.mon != nil {
		st := s.mon.snapshot(nil)
		for _, m := range s.data.modules(st) {
			if m.State == "bad" {
				add(m.Name, "Проверьте службу в настройках", true)
			} else if m.State == "ok" {
				add(m.Name, "Работает", false)
			}
		}
		if st.DiskTotal > 0 {
			free := st.DiskTotal - min(st.DiskUsed, st.DiskTotal)
			add("Диск", "Свободно "+size(free), free < 512*1024*1024)
		}
	}
	if s.checked.IsZero() {
		add("Сайт и TLS", "Ожидается первая проверка", false)
	} else if len(s.problems) > 0 {
		add("Сайт и TLS", fmt.Sprintf("Предупреждений %d · см. Сервер", len(s.problems)), true)
	} else {
		add("Сайт и TLS", "Проверено "+s.checked.In(s.data.zone()).Format("02.01 15:04"), false)
	}
	if s.data.BackupOn && s.backupDue(time.Now().Add(-time.Hour)) {
		add("Копии", "Нет свежей копии за 25 часов", true)
	} else if info := s.backupInfo(); info != "" {
		add("Копии", info, false)
	} else {
		add("Копии", "Сохранённых копий нет", false)
	}
	if s.taskNow(time.Now()).State == "error" {
		add("Задания", "Последняя операция завершилась ошибкой", true)
	}
	return out
}

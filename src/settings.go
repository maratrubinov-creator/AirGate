package main

// Protocol settings and requests to the root helper.

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	xhttpModes = []string{"stream-one", "stream-up", "packet-up", "auto"}
	pathRe     = regexp.MustCompile(`^/[A-Za-z0-9_/-]{3,64}$`)
	hopRe      = regexp.MustCompile(`^([0-9]{4,5})-([0-9]{4,5})$`)
	taskDir    = "/var/lib/vpnpanel-task" // written only by the root helper
)

func (d *Data) HyPort() int {
	if d.HyPortSet == 0 {
		return portPublic
	}
	return d.HyPortSet
}

func (d *Data) XHTTPMode() string {
	if d.XMode == "" {
		return "stream-one"
	}
	return d.XMode
}

func (d *Data) XHTTPMux() int {
	if d.XMux == 0 {
		return 2
	}
	return d.XMux
}

// hop returns the redirected range, or zeros when port hopping is off.
func (d *Data) hop() (from, to int) {
	if m := hopRe.FindStringSubmatch(d.HyHop); m != nil {
		from, _ = strconv.Atoi(m[1])
		to, _ = strconv.Atoi(m[2])
	}
	return
}

func userPort(p int) bool { return p == portPublic || p >= 1024 && p <= 65535 }

func (d *Data) validateSettings() error {
	if d.HyPortSet != 0 && !userPort(d.HyPortSet) {
		return errors.New("порт Hysteria: 443 или от 1024 до 65535")
	}
	if d.HyHop != "" {
		from, to := d.hop()
		if from < 1024 || to > 65535 || from >= to {
			return errors.New("диапазон портов записывается как 20000-30000 (от 1024)")
		}
	}
	if d.HyUp < 0 || d.HyUp > 100000 || d.HyDown < 0 || d.HyDown > 100000 {
		return errors.New("скорость: от 0 до 100000 Мбит/с")
	}
	if d.HyObfs != "" && !hexRe.MatchString(d.HyObfs) {
		return errors.New("неверный пароль обфускации")
	}
	if d.XMode != "" && !slices.Contains(xhttpModes, d.XMode) {
		return errors.New("неизвестный режим XHTTP")
	}
	if d.XMux < 0 || d.XMux > 16 {
		return errors.New("соединений XHTTP: от 1 до 16")
	}
	if d.XHTTPPath != "" && !pathRe.MatchString(d.XHTTPPath) {
		return errors.New("путь XHTTP: начинается с /, от 3 латинских букв и цифр")
	}
	// Checked here, so that neither of the two forms can set up the clash.
	if d.Tune.HyBBR && (d.HyUp > 0 || d.HyDown > 0) {
		return errors.New("пределы скорости Hysteria и «не учитывать скорость приложения» вместе не задаются")
	}
	return d.Tune.validate()
}

type task struct{ State, Name, Log string }

func (t task) Running() bool { return t.State == "running" }

// The helper is stopped after 15 minutes (vpnpanel-task.service), so a task that
// started longer ago and still says "running" has died without a report.
const taskLimit = 16 * time.Minute

func readTask() task {
	b, err := os.ReadFile(filepath.Join(taskDir, "result"))
	if err != nil {
		return task{}
	}
	state, name, _ := strings.Cut(strings.TrimSpace(string(b)), " ")
	log := filepath.Join(taskDir, "log")
	t := task{state, name, tail(log)}
	if st, err := os.Stat(filepath.Join(taskDir, "result")); state == "running" && err == nil && time.Since(st.ModTime()) > taskLimit {
		t.State, t.Log = "error", t.Log+"\nзадача прервана: помощник не сообщил об окончании"
	}
	// Package managers talk a lot: keep the stage when it has scrolled away.
	if t.Step() == "" {
		whole, _ := os.ReadFile(log)
		if stage := (task{Log: string(whole)}).Step(); stage != "" {
			t.Log = "== " + stage + "\n" + t.Log
		}
	}
	return t
}

// Line is the latest thing the task has said below its stage.
func (t task) Line() string {
	lines := strings.Split(t.Log, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if strings.HasPrefix(l, "== ") {
			break
		}
		if l != "" {
			return l
		}
	}
	return ""
}

var percentRe = regexp.MustCompile(`\((\d{1,3}) %\)$`)

// Percent of the download being reported, or -1 when it cannot be told.
func (t task) Percent() int {
	if m := percentRe.FindStringSubmatch(t.Line()); m != nil {
		n, _ := strconv.Atoi(m[1])
		return min(n, 100)
	}
	return -1
}

// rowOf names the protocol whose installation each task is.
var rowOf = map[string]string{"hysteria": "hy2", "awg": "awg", "telegram": "tg"}

// InRow tells whether the Protocols tab shows the task in a row of its own.
func (t task) InRow() bool { return rowOf[t.Name] != "" }

// install asks the helper to add or remove a protocol and remembers it, so that
// the page opened right after already shows it running.
func (s *server) install(words ...string) error {
	at := time.Now()
	if err := request(s.dir, words...); err != nil {
		return err
	}
	s.wanted, s.wantedAt = task{State: "running", Name: words[0]}, at
	return nil
}

// Step is the latest stage the task has announced in its log.
func (t task) Step() string {
	step := ""
	for _, l := range strings.Split(t.Log, "\n") {
		if s, ok := strings.CutPrefix(l, "== "); ok {
			step = s
		} else if strings.HasPrefix(l, "перезапуск ") || strings.HasPrefix(strings.TrimSpace(l), "профиль ") {
			step = strings.TrimSpace(l)
		}
	}
	return step
}

// Maintaining tells whether the overlay should follow the task.
func (t task) Maintaining() bool { return t.Running() && strings.HasPrefix(t.Name, "maintain ") }

var updateBatch = regexp.MustCompile(`^all(-xray)?(-hysteria)?(-telemt)?(-nginx)?(-certbot)?(-panel)?$`)

// maintain asks the helper for a task. Everything but looking needs a confirmation.
func (s *server) maintain(do, sure string) error {
	switch {
	case do == "check":
	case sure == "yes" && slices.Contains([]string{"modules", "system", "panel", "restart", "xray", "hysteria", "telemt", "nginx", "certbot"}, do):
	case sure == "yes" && do != "all" && updateBatch.MatchString(do):
	default:
		return errors.New("действие не подтверждено")
	}
	at := time.Now()
	if err := request(s.dir, "maintain", do); err != nil {
		return err
	}
	s.wanted, s.wantedAt = task{State: "running", Name: "maintain " + do}, at
	return nil
}

// taskNow is the helper's last report. Until it speaks of the task just
// requested, that task counts as running: the old report is not its result.
func (s *server) taskNow(now time.Time) task {
	if s.readTask != nil {
		return *s.readTask
	}
	t := readTask()
	if s.wantedAt.IsZero() {
		return t
	}
	st, err := os.Stat(filepath.Join(taskDir, "result"))
	if err == nil && st.ModTime().After(s.wantedAt.Add(-time.Second)) && t.Name == s.wanted.Name {
		s.wantedAt = time.Time{}
		return t
	}
	if now.Sub(s.wantedAt) > 30*time.Second {
		s.wantedAt = time.Time{}
		return task{State: "error", Name: s.wanted.Name, Log: "помощник на сервере не отвечает"}
	}
	return s.wanted
}

// request leaves one line for the root helper, which accepts a fixed set of commands.
func available(dir string) error {
	if _, err := os.Lstat(filepath.Join(dir, "task")); !os.IsNotExist(err) {
		return errors.New("предыдущая задача ожидает выполнения")
	}
	if readTask().Running() {
		return errors.New("предыдущая задача ещё выполняется")
	}
	if _, err := os.Stat(taskDir); err != nil {
		return errors.New("помощник не установлен: запустите на сервере update.sh")
	}
	return nil
}

func request(dir string, words ...string) error {
	if err := available(dir); err != nil {
		return err
	}
	// Publish only complete requests. Link never replaces a pending job.
	tmp := filepath.Join(dir, ".request-"+randHex(8))
	defer os.Remove(tmp)
	defer os.Remove(tmp + ".tmp")
	if err := writeAtomic(tmp, []byte(strings.Join(words, " ")+"\n"), 0o600); err != nil {
		return err
	}
	return os.Link(tmp, filepath.Join(dir, "task"))
}

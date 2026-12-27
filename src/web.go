package main

// The server itself and the way every request takes: the hidden address, the
// sign-in and the check of the form token. Pages are in pages.go, buttons in
// actions*.go.

import (
	"bytes"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed page.html
var pageHTML string

// share is a QR code with its buttons: copy the link, copy or save the picture.
type share struct {
	ID, Value, File string // File: a configuration to download, may be empty
	QR              template.HTML
}

// who is what the dialogs about one user need.
type who struct{ Base, CSRF, ID, Name, From string }

// sure is a confirmation popup that posts one field.
type sure struct{ Base, CSRF, ID, Title, Text, Action, Field, Value, Button string }

var page = template.Must(template.New("p").Funcs(template.FuncMap{
	"icon": icon,
	"sure": func(base, csrf, id, title, text, action, field, value, button string) sure {
		return sure{base, csrf, id, title, text, action, field, value, button}
	},
	"who":   func(base, csrf, id, name, from string) who { return who{base, csrf, id, name, from} },
	"share": func(id string, qr template.HTML, value, file string) share { return share{id, value, file, qr} },
}).Parse(pageHTML))

type tabInfo struct{ ID, Title string }

// tabs of the panel; the first one lives at the panel root.
var tabs = []tabInfo{{"", "Сервер"}, {"protocols", "Протоколы"}, {"users", "Пользователи"}, {"site", "Сайт"}, {"settings", "Настройки"}}

func isTab(path string) bool {
	return slices.ContainsFunc(tabs, func(t tabInfo) bool { return t.ID == path })
}

func validName(s string) bool { return s != "" && len([]rune(s)) <= 40 }

type server struct {
	events  *eventBook
	checked time.Time

	mu       sync.Mutex
	dir      string
	data     *Data
	sessions map[string]session
	fails    int       // wrong passwords from everywhere, the backstop
	blocked  time.Time // the backstop is closed until then
	guesses  map[string]guess
	mon      *monitor
	problems []string // what the last look at the sites found
	traffic  *meter
	clients  *registry
	online   map[string]online // connected right now
	asking   sync.Mutex        // guards asked, one refresh at a time
	asked    time.Time
	awg      awgSeen
	queue    queue
	wanted   task      // the maintenance task last requested
	wantedAt time.Time // and when; zero once the helper has answered
	readTask *task     // captured for a single read-only page request
}

// count adds up traffic while the panel runs.
func (s *server) count() {
	// The interface counters keep growing while the panel restarts, so the last
	// values seen are stored to avoid counting them twice.
	lastFile := filepath.Join(s.dir, "awg-last.json")
	last := map[string][2]uint64{}
	if b, err := os.ReadFile(lastFile); err == nil {
		json.Unmarshal(b, &last)
	}
	for now := range time.Tick(trafficInt) {
		s.mu.Lock()
		data := s.data
		s.mu.Unlock()
		d := collect(hy2APISecret(data))
		if b, err := os.ReadFile(filepath.Join(taskDir, "awg-transfer")); err == nil {
			seen := parseAWGTransfer(b)
			awgDelta(data, seen, last, d)
			last = seen
			j, _ := json.Marshal(last)
			writeAtomic(lastFile, j, 0o600)
		}
		s.traffic.add(d, now)
		s.mu.Lock()
		devices, current := s.data.Devices, s.online
		s.mu.Unlock()
		s.traffic.recordDay(now, d, devices, current)
	}
}

// The public site runs no scripts: it shares the address with the panel. nginx
// sends the same header, so that an answer of the panel does not stand out.
const siteCSP = "script-src 'none'; object-src 'none'; base-uri 'self'"

func notFound(w http.ResponseWriter) {
	h := w.Header()
	for _, k := range []string{"Cache-Control", "Content-Security-Policy", "Referrer-Policy", "X-Content-Type-Options"} {
		h.Del(k)
	}
	h.Set("Content-Security-Policy", siteCSP)
	b, err := os.ReadFile(filepath.Join(siteDir, "404.html"))
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	w.Write(b)
}

const csp = "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'; connect-src 'self'; frame-src 'self'; img-src blob: data:"

func (s *server) base() string { return "/" + s.data.PanelPath + "/" }

func (s *server) session(r *http.Request) (session, bool) {
	c, err := r.Cookie("s")
	if err != nil {
		return session{}, false
	}
	x, ok := s.sessions[sid(c.Value)]
	if !ok || time.Now().After(x.expires) {
		delete(s.sessions, sid(c.Value))
		return session{}, false
	}
	return x, true
}

// showsOnline tells which pages need to know who is connected.
func (s *server) showsOnline(url string) bool {
	s.mu.Lock()
	base := s.base()
	s.mu.Unlock()
	path, ok := strings.CutPrefix(url, base)
	return ok && (path == "" || path == "users" || path == "online" || strings.HasPrefix(path, "user/"))
}

func (s *server) signedIn(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.session(r)
	return ok && strings.HasPrefix(r.URL.Path, s.base())
}

// apply changes a copy of the data and keeps it only if Xray accepts it.
func (s *server) apply(change func(*Data)) error {
	return s.applyWith(change, nil)
}

// applyWith runs under mu. Prepare durable settings before touching services.
// A leftover candidate tells startup to reconcile with the committed revision.
func (s *server) applyWith(change func(*Data), job func(*Data) []string) error {
	b, _ := json.Marshal(s.data)
	next := &Data{}
	json.Unmarshal(b, next)
	change(next)
	if err := next.Validate(); err != nil {
		return err
	}
	var words []string
	if job != nil {
		words = job(next)
	}
	if len(words) > 0 {
		if err := available(s.dir); err != nil {
			return err
		}
	}
	if err := stageSettings(s.dir, next); err != nil {
		return err
	}
	rollback := func(cause error) error {
		if err := render(s.dir, s.data); err != nil {
			return errors.Join(cause, errors.New("проверьте восстановление конфигурации"), err)
		}
		os.Remove(filepath.Join(s.dir, "data.json.tmp"))
		return cause
	}
	if err := render(s.dir, next); err != nil {
		return rollback(err)
	}
	if err := commitSettings(s.dir); err != nil {
		return rollback(err)
	}
	if len(words) > 0 {
		if err := s.install(words...); err != nil {
			b, _ := json.MarshalIndent(s.data, "", "  ")
			if restore := writeAtomic(filepath.Join(s.dir, "data.json"), b, 0o600); restore != nil {
				s.data = next
				return errors.Join(errors.New("настройки сохранены, системная задача не запущена, проверьте сеть"), err, restore)
			}
			return rollback(err)
		}
	}
	s.data = next
	return nil
}

// rename changes only the label, so the VPN configs are not rewritten and
// nobody gets disconnected by a service restart.
func (s *server) rename(id, name string) error {
	next := *s.data
	next.Devices = slices.Clone(s.data.Devices)
	for i := range next.Devices {
		if next.Devices[i].ID == id {
			next.Devices[i].Name = name
		}
	}
	if err := save(s.dir, &next); err != nil {
		return err
	}
	s.data = &next
	return nil
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", csp)
	// A site archive is large: only a signed-in owner may send one, and it is
	// read before taking the lock so that nobody else has to wait.
	if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/siteupload") && s.signedIn(r) {
		r.Body = http.MaxBytesReader(w, r.Body, maxUpload+1<<20)
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, "архив больше 20 МБ или загрузка прервана", http.StatusRequestEntityTooLarge)
			return
		}
		defer r.MultipartForm.RemoveAll()
	} else {
		// The body is read to its end before the lock: sent slowly, it would
		// otherwise hold up every other request.
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(b))
	}
	// Pages never wait for the VPN servers: only the status poll does, while the
	// rest is shown with what is already known.
	if r.Method == http.MethodGet && s.signedIn(r) && s.showsOnline(r.URL.Path) {
		if strings.HasSuffix(r.URL.Path, "/online") {
			s.refreshOnline()
		} else {
			go s.refreshOnline()
		}
	}
	s.mu.Lock()
	locked := true
	defer func() {
		if locked {
			s.mu.Unlock()
		}
	}()

	if token, ok := strings.CutPrefix(r.URL.Path, "/s/"); ok {
		// While the VPN is paused apps keep the profiles they have.
		if s.data.Paused {
			http.Error(w, "VPN выключен", http.StatusServiceUnavailable)
			return
		}
		for _, x := range s.data.Devices {
			if subtle.ConstantTimeCompare([]byte(token), []byte(x.Token)) == 1 && x.acceptsSubscription(time.Now(), s.data.zone()) {
				if r.URL.Query().Has("page") {
					h.Set("Content-Type", "text/html; charset=utf-8")
					h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'none'; base-uri 'none'")
					io.WriteString(w, s.subscriberPage(x, time.Now()))
					return
				}
				s.clients.seen(x.ID, r.Header, time.Now())
				y, ok := clashConfig(s.data, x)
				if r.URL.Query().Has("clash") && !ok {
					http.Error(w, "для Clash нет подходящих профилей: нужен VLESS Vision или Hysteria 2", http.StatusNotFound)
					return
				}
				if ok && (r.URL.Query().Has("clash") || wantsClash(r.UserAgent())) {
					clashHeaders(h, s.data, x, s.traffic.get(x.ID, time.Now()))
					io.WriteString(w, y)
					return
				}
				h.Set("Content-Type", "text/plain; charset=utf-8")
				profileHeaders(h, s.data, x, s.traffic.get(x.ID, time.Now()))
				io.WriteString(w, subscription(s.data, x))
				return
			}
		}
		notFound(w)
		return
	}
	path, ok := strings.CutPrefix(r.URL.Path, s.base())
	if !ok {
		notFound(w)
		return
	}
	sess, in := s.session(r)

	if r.Method == http.MethodPost && path == "login" {
		s.login(w, r)
		return
	}
	if !in {
		s.show(w, r, view{Login: true})
		return
	}
	if r.Method == http.MethodGet && path == "switch-result" {
		id := r.URL.Query().Get("id")
		if id != "" && id == s.queue.batch {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		for _, result := range s.queue.results {
			if result.id == id {
				if result.failed {
					w.WriteHeader(http.StatusConflict)
				} else {
					w.WriteHeader(http.StatusNoContent)
				}
				return
			}
		}
		w.WriteHeader(http.StatusGone)
		return
	}
	if r.Method != http.MethodPost {
		// Writers publish new Data and online maps rather than mutating them.
		// Keep authentication, pending switches and one-shot notices atomic.
		reader := s.readView(path)
		locked = false
		s.mu.Unlock()
		reader.get(w, r, sess, path)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.PostFormValue("csrf")), []byte(sess.csrf)) != 1 {
		http.Error(w, "bad csrf", http.StatusForbidden)
		return
	}
	s.press(w, r, sess, path)
}

// guess is what one address has got wrong lately.
type guess struct {
	fails int
	until time.Time
}

const (
	ipFails   = 5  // wrong passwords of one address before it waits a minute
	allFails  = 40 // wrong passwords from anywhere before every stranger waits
	lockSpan  = time.Minute
	guessKeep = 1024 // addresses remembered
)

// clientIP is the address of the visitor. Nginx sits in front of the panel and
// replaces X-Forwarded-For with the real address, so the header is believed only
// when the request comes from the same machine.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if f := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); f != "" {
			if i := strings.LastIndex(f, ","); i >= 0 {
				f = strings.TrimSpace(f[i+1:])
			}
			if net.ParseIP(f) != nil {
				return f
			}
		}
	}
	return host
}

// locked tells whether strangers from this address must wait.
func (s *server) locked(ip string) bool {
	now := time.Now()
	return now.Before(s.blocked) || now.Before(s.guesses[ip].until)
}

func (s *server) lockIP(ip string) {
	if s.guesses == nil {
		s.guesses = map[string]guess{}
	}
	s.guesses[ip] = guess{until: time.Now().Add(lockSpan)}
}

func (s *server) unlockAll() {
	s.guesses, s.blocked, s.fails = nil, time.Time{}, 0
}

// wrongPassword counts a bad guess: five from one address close the door for
// that address for a minute, and many from everywhere close it for strangers.
func (s *server) wrongPassword(ip string) {
	now := time.Now()
	if s.guesses == nil {
		s.guesses = map[string]guess{}
	}
	if len(s.guesses) >= guessKeep {
		for k, g := range s.guesses {
			if now.After(g.until) {
				delete(s.guesses, k)
			}
		}
		if len(s.guesses) >= guessKeep { // all busy: the backstop holds
			s.guesses = map[string]guess{}
		}
	}
	g := s.guesses[ip]
	if now.After(g.until) && !g.until.IsZero() {
		g = guess{}
	}
	if g.fails++; g.fails >= ipFails {
		g = guess{until: now.Add(lockSpan)}
	}
	s.guesses[ip] = g
	if s.fails++; s.fails >= allFails {
		s.blocked, s.fails = now.Add(lockSpan), 0
	}
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	known := s.knownBrowser(r)
	if known == "" && s.locked(clientIP(r)) {
		s.show(w, r, view{Login: true, Error: "Слишком много попыток. Подождите минуту."})
		return
	}
	if !s.data.CheckPassword(r.PostFormValue("password")) {
		if known != "" {
			s.badFrom(known)
		} else {
			s.wrongPassword(clientIP(r))
		}
		s.show(w, r, view{Login: true, Error: "Неверный пароль"})
		return
	}
	delete(s.guesses, clientIP(r))
	id := randHex(32)
	s.sessions[sid(id)] = session{randHex(32), time.Now().Add(sessionLife)}
	s.keepSessions()
	http.SetCookie(w, &http.Cookie{Name: "s", Value: id, Path: s.base(), HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	s.events.add("Вход в панель", false)
	s.trust(w, r) // after the session, which stays the first cookie
	http.Redirect(w, r, s.base(), http.StatusSeeOther)
	return
}

// readView is called with s.mu held. Never copy a live mutex or a session map.
// The monitor, traffic meter and client registry have their own locks.
func (s *server) readView(path string) *server {
	v := &server{
		events: s.events, checked: s.checked,
		dir: s.dir, data: s.data, mon: s.mon, online: s.online,
		traffic: s.traffic, clients: s.clients, problems: slices.Clone(s.problems),
	}
	if path == "online" {
		v.queue.failed, s.queue.failed = s.queue.failed, ""
		return v
	}
	if len(s.queue.changes) != 0 && path != "stats" && path != "task" {
		v.data = s.planned()
	}
	if path != "stats" && !strings.HasPrefix(path, "awgconf/") {
		current := s.taskNow(time.Now())
		v.readTask = &current
	}
	return v
}

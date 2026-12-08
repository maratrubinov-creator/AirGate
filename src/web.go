package main

import (
	"bytes"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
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
	"sure": func(base, csrf, id, title, text, action, field, value, button string) sure {
		return sure{base, csrf, id, title, text, action, field, value, button}
	},
	"who":   func(base, csrf, id, name, from string) who { return who{base, csrf, id, name, from} },
	"share": func(id string, qr template.HTML, value, file string) share { return share{id, value, file, qr} },
}).Parse(pageHTML))

type theme struct{ ID, Title string }

// The theme is a per-browser choice, kept in a cookie. Without one the panel
// follows the system.
var themes = []theme{{"light", "Светлая"}, {"protoka", "Protoka"}, {"dark", "Тёмная"}}

// tabs of the panel; the first one lives at the panel root.
var tabs = []theme{{"", "Сервер"}, {"protocols", "Протоколы"}, {"users", "Пользователи"}, {"site", "Сайт"}, {"settings", "Настройки"}}

func isTab(path string) bool {
	return slices.ContainsFunc(tabs, func(t theme) bool { return t.ID == path })
}

func knownTheme(id string) bool {
	return slices.ContainsFunc(themes, func(t theme) bool { return t.ID == id })
}

// siteForm reads the generator form of the site tab.
func siteForm(r *http.Request) siteContent {
	seed, _ := strconv.ParseUint(r.PostFormValue("seed"), 10, 32)
	return siteContent{r.PostFormValue("template"), r.PostFormValue("name"), r.PostFormValue("tagline"), r.PostFormValue("about"),
		r.PostFormValue("entries"), r.PostFormValue("layout"), r.PostFormValue("motif"), uint32(seed)}
}

func validName(s string) bool { return s != "" && len([]rune(s)) <= 40 }

var siteActions = map[string]bool{"sitebuild": true, "siteupload": true, "siterestore": true, "restartweb": true}

type server struct {
	mu       sync.Mutex
	dir      string
	data     *Data
	sessions map[string]session
	fails    int
	blocked  time.Time
	mon      *monitor
	traffic  *meter
	clients  *registry
	online   map[string]online // connected right now
	asking   sync.Mutex        // guards asked, one refresh at a time
	asked    time.Time
	awg      awgSeen
	queue    queue
	wanted   task      // the maintenance task last requested
	wantedAt time.Time // and when; zero once the helper has answered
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
	}
}

type view struct {
	Base, CSRF, Message, Error, Status, Log string
	Login                                   bool
	Data                                    *Data
	Fingerprints                            []string
	Device                                  *Device
	Sub                                     string
	SubQR                                   template.HTML
	Nonce, Theme                            string
	Themes                                  []theme
	Tabs                                    []theme
	Tab, Here                               string
	Active                                  int
	Services                                []service
	Use                                     map[string]useView
	Total, Notice                           string
	Task                                    task
	Modes                                   []string
	Site                                    siteContent
	Templates                               []siteTemplate
	Layouts                                 []siteLayout
	Motifs                                  []siteChoice
	Certs                                   []certView
	AWGReady                                bool
	AWGConf                                 string
	AWGQR                                   template.HTML
	Users                                   map[string]userView
	Online                                  int
	Clients                                 []clientView
	Switches                                []switchView
	Versions                                versions
}

type userView struct {
	Now      string // how the user is connected, empty: not at all
	Devices  int    // devices known from the subscription
	Protocol []string
}

type clientView struct{ Key, Title, Detail string }

type switchView struct {
	ID, Name, Note string
	On, Usable     bool
	Links          []linkView // profiles of this protocol for this user
}

// Short names, as shown in the list of users.
var protocolTags = map[string]string{"xhttp": "VLESS XHTTP", "vision": "VLESS Vision", "hy2": "Hysteria 2", "awg": "AmneziaWG", "tg": "Telegram"}

type useView struct{ Month, MonthUp, MonthDown, All, Seen string }

type service struct {
	ID, Name, About string
	On, OK, Absent  bool
}

type linkView struct {
	Title, URL string
	QR         template.HTML
}

func qr(s string) template.HTML {
	cmd := exec.Command("qrencode", "-t", "SVG", "-m", "2", "-o", "-")
	cmd.Stdin = strings.NewReader(s)
	out, err := cmd.Output()
	if err != nil {
		return "<p>QR недоступен</p>"
	}
	if i := bytes.Index(out, []byte("<svg")); i >= 0 {
		return template.HTML(out[i:]) // generated by qrencode from our own links
	}
	return ""
}

func notFound(w http.ResponseWriter) {
	h := w.Header()
	for _, k := range []string{"Cache-Control", "Content-Security-Policy", "Referrer-Policy", "X-Content-Type-Options"} {
		h.Del(k)
	}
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

// serverHas tells whether the server offers the protocol to anyone at all.
func (d *Data) serverHas(p string) bool {
	switch p {
	case "hy2":
		return d.On(p) && hy2Ready()
	case "awg":
		return d.On(p) && d.AWG != nil && awgReady()
	case "tg":
		return d.tgOn() && (d.On("tgweb") || d.On("tgtls"))
	}
	return d.On(p)
}

func switches(d *Data, x Device) []switchView {
	var out []switchView
	for _, p := range []struct{ id, name string }{{"xhttp", "VLESS + XHTTP + REALITY"}, {"vision", "VLESS + Vision + REALITY"},
		{"hy2", "Hysteria 2"}, {"awg", "AmneziaWG"}, {"tg", "Telegram: web proxy и Fake TLS"}} {
		v := switchView{ID: p.id, Name: p.name, On: x.Allows(p.id), Usable: d.serverHas(p.id)}
		if !v.Usable {
			v.Note = "выключен или не установлен на сервере"
		}
		out = append(out, v)
	}
	return out
}

func connectedText(o online) string {
	var parts []string
	for _, p := range []struct {
		name string
		n    int
	}{{"VLESS", o.VLESS}, {"Hysteria", o.Hy2}, {"AmneziaWG", o.AWG}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", p.name, p.n))
		}
	}
	return strings.Join(parts, " · ")
}

func clientViews(l []client) []clientView {
	var out []clientView
	for _, c := range l {
		title := c.Model
		if title == "" {
			title = c.App
		}
		var detail []string
		for _, v := range []string{c.OS, c.App} {
			if v != "" && v != title {
				detail = append(detail, v)
			}
		}
		detail = append(detail, "обновлял подписку "+c.Last.UTC().Format("02.01 15:04")+" UTC")
		out = append(out, clientView{c.Key, title, strings.Join(detail, " · ")})
	}
	return out
}

func (s *server) show(w http.ResponseWriter, r *http.Request, v view) {
	v.Theme, v.Themes = "auto", themes
	if c, err := r.Cookie("theme"); err == nil && knownTheme(c.Value) {
		v.Theme = c.Value
	}
	v.Tabs = tabs
	if v.Data != nil {
		now, month := time.Now(), uint64(0)
		v.Use = map[string]useView{}
		for _, x := range v.Data.Devices {
			u := s.traffic.get(x.ID, now)
			seen := "ещё не подключалось"
			if !u.Seen.IsZero() {
				seen = u.Seen.Format("02.01 15:04") + " UTC"
				if now.Sub(u.Seen) < 2*trafficInt {
					seen = "сейчас"
				}
			}
			v.Use[x.ID] = useView{size(u.MonthUp + u.MonthDown), size(u.MonthUp), size(u.MonthDown), size(u.Up + u.Down), seen}
			month += u.MonthUp + u.MonthDown
		}
		v.Total = size(month)
		v.Users = map[string]userView{}
		for _, x := range v.Data.Devices {
			u := userView{Devices: len(s.clients.of(x.ID))}
			if o := s.online[x.ID]; !x.Disabled && o.Total() > 0 {
				u.Now = connectedText(o)
				v.Online += o.Total()
			}
			for _, p := range userProtocols {
				if x.Allows(p) && v.Data.serverHas(p) {
					u.Protocol = append(u.Protocol, protocolTags[p])
				}
			}
			v.Users[x.ID] = u
		}
	}
	v.Base = s.base()
	if !v.Login {
		v.Task = s.taskNow(time.Now()) // shown in the side panel of every page
	}
	v.Nonce = randHex(16)
	if v.Data != nil {
		for _, x := range v.Data.Devices {
			if !x.Disabled {
				v.Active++
			}
		}
	}
	w.Header().Set("Content-Security-Policy", csp+"; script-src 'nonce-"+v.Nonce+"'")
	if err := page.Execute(w, v); err != nil {
		log.Print(err)
	}
}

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
	b, _ := json.Marshal(s.data)
	next := &Data{}
	json.Unmarshal(b, next)
	change(next)
	if err := next.Validate(); err != nil {
		return err
	}
	if err := render(s.dir, next); err != nil {
		return err
	}
	if err := save(s.dir, next); err != nil {
		return err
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
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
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
	defer s.mu.Unlock()

	if token, ok := strings.CutPrefix(r.URL.Path, "/s/"); ok {
		// While the VPN is paused apps keep the profiles they have.
		if s.data.Paused {
			http.Error(w, "VPN выключен", http.StatusServiceUnavailable)
			return
		}
		for _, x := range s.data.Devices {
			if !x.Disabled && subtle.ConstantTimeCompare([]byte(token), []byte(x.Token)) == 1 {
				s.clients.seen(x.ID, r.Header, time.Now())
				h.Set("Content-Type", "text/plain; charset=utf-8")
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
		if time.Now().Before(s.blocked) {
			s.show(w, r, view{Login: true, Error: "Слишком много попыток. Подождите минуту."})
			return
		}
		if !s.data.CheckPassword(r.PostFormValue("password")) {
			if s.fails++; s.fails >= 5 {
				s.blocked, s.fails = time.Now().Add(time.Minute), 0
			}
			s.show(w, r, view{Login: true, Error: "Неверный пароль"})
			return
		}
		s.fails = 0
		id := randHex(32)
		s.sessions[sid(id)] = session{randHex(32), time.Now().Add(sessionLife)}
		s.keepSessions()
		http.SetCookie(w, &http.Cookie{Name: "s", Value: id, Path: s.base(), HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, s.base(), http.StatusSeeOther)
		return
	}
	if !in {
		s.show(w, r, view{Login: true})
		return
	}

	if r.Method == http.MethodPost {
		if subtle.ConstantTimeCompare([]byte(r.PostFormValue("csrf")), []byte(sess.csrf)) != 1 {
			http.Error(w, "bad csrf", http.StatusForbidden)
			return
		}
		id := r.PostFormValue("id")
		var err error
		// The overlay asks without leaving the page.
		if path == "maintain" && r.Header.Get("X-Panel") == "task" {
			if err := s.maintain(r.PostFormValue("do"), r.PostFormValue("sure")); err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		background := r.Header.Get("X-Panel") == "bg"
		if background && path != "theme" {
			change, net := s.switchChange(path, r)
			if change == nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			s.later(change, net)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		switch path {
		case "add":
			name := strings.TrimSpace(r.PostFormValue("name"))
			if !validName(name) {
				break
			}
			err = s.apply(func(d *Data) {
				d.Devices = append(d.Devices, Device{ID: randHex(4), Name: name, UUID: newUUID(), Token: randHex(16)})
				if d.AWG != nil {
					d.numberDevices()
				}
			})
		case "rename":
			name := strings.TrimSpace(r.PostFormValue("name"))
			if !validName(name) {
				break
			}
			if err = s.rename(id, name); err == nil && r.PostFormValue("from") != "list" &&
				slices.ContainsFunc(s.data.Devices, func(x Device) bool { return x.ID == id }) {
				http.Redirect(w, r, s.base()+"user/"+id, http.StatusSeeOther)
				return
			}
		case "theme":
			if t := r.PostFormValue("theme"); knownTheme(t) {
				http.SetCookie(w, &http.Cookie{Name: "theme", Value: t, Path: s.base(), MaxAge: 365 * 24 * 3600,
					HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
			}
			if background {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			// Return to the page the menu was opened on, and nowhere else.
			back := r.PostFormValue("back")
			if d, ok := strings.CutPrefix(back, "user/"); !isTab(back) &&
				!(ok && slices.ContainsFunc(s.data.Devices, func(x Device) bool { return x.ID == d })) {
				back = ""
			}
			http.Redirect(w, r, s.base()+back, http.StatusSeeOther)
			return
		case "toggle":
			err = s.apply(func(d *Data) {
				for i := range d.Devices {
					if d.Devices[i].ID == id {
						v := r.PostFormValue("on")
						d.Devices[i].Disabled = v == "0" || v == "" && !d.Devices[i].Disabled
					}
				}
			})
		case "delete":
			if r.PostFormValue("sure") == "yes" {
				if err = s.apply(func(d *Data) {
					d.Devices = slices.DeleteFunc(d.Devices, func(x Device) bool { return x.ID == id })
				}); err == nil {
					s.clients.forget(id, "")
				}
			}
		case "newlink":
			if r.PostFormValue("sure") != "yes" || !slices.ContainsFunc(s.data.Devices, func(x Device) bool { return x.ID == id }) {
				break
			}
			keys := r.PostFormValue("keys") == "yes"
			if err = s.apply(func(d *Data) {
				for i := range d.Devices {
					if d.Devices[i].ID != id {
						continue
					}
					d.Devices[i].Token = randHex(16)
					// Every other secret of the user is derived from the UUID.
					if keys {
						d.Devices[i].UUID = newUUID()
					}
				}
			}); err == nil {
				// The list is made of those who used the old link.
				s.clients.forget(id, "")
				http.Redirect(w, r, s.base()+"user/"+id, http.StatusSeeOther)
				return
			}
		case "userproto", "forget":
			if !slices.ContainsFunc(s.data.Devices, func(x Device) bool { return x.ID == id }) {
				break
			}
			if path == "forget" {
				if key := r.PostFormValue("key"); key != "" {
					s.clients.forget(id, key)
				}
			} else if p, on := r.PostFormValue("p"), r.PostFormValue("on"); slices.Contains(userProtocols, p) && (on == "1" || on == "0") {
				err = s.apply(func(d *Data) { d.SetUserProtocol(id, p, on == "1") })
			}
			if err == nil {
				http.Redirect(w, r, s.base()+"user/"+id, http.StatusSeeOther)
				return
			}
		case "protocol":
			p, on := r.PostFormValue("p"), r.PostFormValue("on")
			if slices.Contains(protocols, p) && (on == "1" || on == "0") {
				err = s.apply(func(d *Data) { d.SetProtocol(p, on == "1") })
				if err == nil && p == "awg" && s.data.AWG != nil {
					err = request(s.dir, "net")
				}
			}
		case "password":
			if time.Now().Before(s.blocked) {
				s.main(w, r, sess, "settings", "Слишком много попыток. Подождите минуту.")
				return
			}
			old, p := r.PostFormValue("old"), r.PostFormValue("new")
			switch {
			case !s.data.CheckPassword(old):
				if s.fails++; s.fails >= 5 {
					s.blocked, s.fails = time.Now().Add(time.Minute), 0
				}
				s.main(w, r, sess, "settings", "Текущий пароль неверный")
				return
			case len([]rune(p)) < 10 || len(p) > 200:
				s.main(w, r, sess, "settings", "Новый пароль: не короче 10 символов")
				return
			case p != r.PostFormValue("again"):
				s.main(w, r, sess, "settings", "Новые пароли не совпадают")
				return
			}
			s.fails = 0
			next := *s.data
			next.SetPassword(p)
			if err = save(s.dir, &next); err == nil {
				s.data = &next
				// Everyone else has to sign in again.
				c, _ := r.Cookie("s")
				s.sessions = map[string]session{sid(c.Value): sess}
				s.keepSessions()
				http.Redirect(w, r, s.base()+"settings?changed", http.StatusSeeOther)
				return
			}
		case "awginstall":
			version := r.PostFormValue("version")
			if version == "" {
				version = "3.1"
			}
			if r.PostFormValue("sure") != "yes" {
				break
			}
			if err = s.apply(func(d *Data) {
				if d.AWG == nil {
					from, to := d.hop()
					port := 30000 + rand.IntN(19999)
					for port == d.HyPort() || port >= from && port <= to {
						port = 30000 + rand.IntN(19999)
					}
					d.AWG = newAWG(port, version)
				} else if d.AWG.Version != version {
					a := *d.AWG
					a.Version = version
					a.shuffle()
					d.AWG = &a
				}
				d.numberDevices()
				d.SetProtocol("awg", true)
			}); err == nil {
				err = request(s.dir, "awg", "install")
			}
		case "awg":
			if s.data.AWG == nil {
				break
			}
			ports := func(d *Data) string { return fmt.Sprint(d.AWG.Port, d.AWG.MTU) }
			before := ports(s.data)
			number := func(k string) int { n, _ := strconv.Atoi(strings.TrimSpace(r.PostFormValue(k))); return n }
			err = s.apply(func(d *Data) {
				a := *d.AWG
				version := r.PostFormValue("version")
				changed := version != a.Version
				a.Port, a.MTU, a.Version = number("port"), number("mtu"), version
				a.DNS, a.I1 = strings.TrimSpace(r.PostFormValue("dns")), strings.TrimSpace(r.PostFormValue("i1"))
				if changed || r.PostFormValue("shuffle") == "yes" {
					a.shuffle()
				}
				d.AWG = &a
			})
			if err == nil && ports(s.data) != before {
				err = request(s.dir, "net")
			}
		case "hysteria":
			number := func(k string) int {
				v := strings.TrimSpace(r.PostFormValue(k))
				if v == "" {
					return 0
				}
				n, e := strconv.Atoi(v)
				if e != nil {
					return -1
				}
				return n
			}
			ports := func(d *Data) string { return fmt.Sprint(d.HyPort(), d.HyHop) }
			before := ports(s.data)
			err = s.apply(func(d *Data) {
				d.HyUp, d.HyDown = number("up"), number("down")
				if d.HyPortSet = number("port"); d.HyPortSet == portPublic {
					d.HyPortSet = 0
				}
				d.HyHop = strings.TrimSpace(r.PostFormValue("hop"))
				switch {
				case r.PostFormValue("obfs") != "yes":
					d.HyObfs = ""
				case d.HyObfs == "":
					d.HyObfs = randHex(12)
				}
			})
			// New ports have to be opened and redirected by the root helper.
			if err == nil && ports(s.data) != before {
				err = request(s.dir, "net")
			}
		case "xhttp":
			mux, e := strconv.Atoi(r.PostFormValue("mux"))
			if e != nil {
				mux = -1
			}
			err = s.apply(func(d *Data) {
				d.XHTTPPath = strings.TrimSpace(r.PostFormValue("path"))
				d.XMode, d.XMux = r.PostFormValue("mode"), mux
			})
		case "telegram":
			web, tls := strings.TrimSpace(r.PostFormValue("web")), strings.TrimSpace(r.PostFormValue("tls"))
			switch {
			case r.PostFormValue("sure") != "yes":
			case r.PostFormValue("do") == "off" && s.data.tgOn():
				err = request(s.dir, "telegram", "off")
			case r.PostFormValue("do") == "on" && !s.data.tgOn():
				c := *s.data
				if err = c.SetTelegram(web, tls, "192.0.2.1"); err == nil {
					err = request(s.dir, "telegram", "on", web, tls)
				}
			}
		case "sitebuild":
			c := siteForm(r)
			if c.Seed == 0 {
				c.Seed = rand.Uint32() | 1
			}
			if r.PostFormValue("sure") == "yes" {
				var files map[string][]byte
				if files, err = buildSite(c); err == nil {
					if err = replaceSite(s.dir, files); err == nil {
						b, _ := json.Marshal(c)
						err = writeAtomic(filepath.Join(s.dir, "site.json"), b, 0o600)
					}
				}
			}
		case "sitepreview":
			files, e := buildSite(siteForm(r))
			// The page runs nothing and may only be framed by the panel itself.
			h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox; frame-ancestors 'self'")
			h.Set("Content-Type", "text/html; charset=utf-8")
			if e != nil {
				io.WriteString(w, `<!doctype html><meta charset="utf-8"><p style="font-family:sans-serif">`+template.HTMLEscapeString(e.Error()))
				return
			}
			w.Write(sitePreview(files))
			return
		case "siteupload":
			f, head, e := r.FormFile("zip")
			if e != nil {
				err = errors.New("выберите ZIP-архив")
				break
			}
			defer f.Close()
			var files map[string][]byte
			if files, err = unzipSite(f, head.Size); err == nil && r.PostFormValue("sure") == "yes" {
				err = replaceSite(s.dir, files)
			}
		case "siterestore":
			from := map[string]string{"previous": filepath.Join(s.dir, "site.prev"), "default": libSite}[r.PostFormValue("from")]
			if from != "" && r.PostFormValue("sure") == "yes" {
				var files map[string][]byte
				if files, err = readSite(from); err != nil || files["index.html"] == nil {
					err = errors.New("такой копии сайта нет")
				} else {
					err = replaceSite(s.dir, files)
				}
			}
		case "restartweb":
			err = request(s.dir, "web")
		case "maintain":
			err = s.maintain(r.PostFormValue("do"), r.PostFormValue("sure"))
		case "vpn":
			if on := r.PostFormValue("on"); r.PostFormValue("sure") == "yes" && (on == "1" || on == "0") {
				err = s.apply(func(d *Data) { d.Paused = on == "0" })
				if err == nil && s.data.AWG != nil && awgReady() {
					err = request(s.dir, "net")
				}
			}
		case "fingerprint":
			if f := r.PostFormValue("fp"); slices.Contains(fingerprints, f) {
				err = s.apply(func(d *Data) { d.Fingerprint = f })
			}
		case "rotate":
			if r.PostFormValue("sure") == "yes" {
				err = s.apply((*Data).RotateKeys)
			}
		case "export":
			h.Set("Content-Type", "application/json")
			h.Set("Content-Disposition", `attachment; filename="vpnpanel-backup.json"`)
			json.NewEncoder(w).Encode(s.data)
			return
		case "logout":
			if c, e := r.Cookie("s"); e == nil {
				delete(s.sessions, sid(c.Value))
				s.keepSessions()
			}
		}
		if err != nil {
			log.Print(err)
			tab := ""
			if slices.Contains([]string{"protocol", "hysteria", "xhttp", "telegram", "awg", "awginstall"}, path) {
				tab = "protocols"
			}
			if siteActions[path] {
				tab = "site"
			}
			if path == "maintain" || path == "vpn" {
				tab = "settings"
			}
			if slices.Contains([]string{"add", "toggle", "delete", "userproto", "rename", "newlink"}, path) {
				tab = "users"
			}
			s.main(w, r, sess, tab, "Не применено: "+err.Error())
			return
		}
		to := s.base()
		// The switch on a user's own page returns there.
		if path == "toggle" && r.PostFormValue("back") == "user" &&
			slices.ContainsFunc(s.data.Devices, func(x Device) bool { return x.ID == id }) {
			http.Redirect(w, r, to+"user/"+id, http.StatusSeeOther)
			return
		}
		if path == "add" || path == "toggle" || path == "delete" || path == "rename" {
			to += "users"
		}
		if slices.Contains([]string{"fingerprint", "rotate", "protocol", "hysteria", "xhttp", "telegram", "awg", "awginstall"}, path) {
			to += "protocols"
		}
		if siteActions[path] {
			to += "site?done"
		}
		if path == "maintain" || path == "vpn" {
			to += "settings"
		}
		http.Redirect(w, r, to, http.StatusSeeOther)
		return
	}

	// A page opened right after a switch already shows the new position.
	if len(s.queue.changes) > 0 && path != "online" {
		current := s.data
		s.data = s.planned()
		defer func() { s.data = current }()
	}

	if path == "online" {
		users, total := map[string]string{}, 0
		for _, x := range s.data.Devices {
			if o := s.online[x.ID]; !x.Disabled && o.Total() > 0 {
				users[x.ID] = connectedText(o)
				total += o.Total()
			}
		}
		h.Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(m{"total": total, "users": users, "error": s.queue.failed})
		s.queue.failed = ""
		return
	}
	if path == "task" {
		t := s.taskNow(time.Now())
		h.Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"state": t.State, "name": t.Name, "step": t.Step(), "log": t.Log})
		return
	}
	if path == "stats" && s.mon != nil {
		h.Set("Content-Type", "application/json")
		st := s.mon.snapshot(r.URL.Query()["q"])
		st.Modules = s.data.modules(st)
		json.NewEncoder(w).Encode(st)
		return
	}

	if id, ok := strings.CutPrefix(path, "awgconf/"); ok {
		for _, x := range s.data.Devices {
			if x.ID == id && x.Num != 0 && s.data.AWG != nil && x.Allows("awg") {
				h.Set("Content-Type", "application/octet-stream")
				h.Set("Content-Disposition", `attachment; filename="awg-`+x.ID+`.conf"`)
				io.WriteString(w, awgClientConfig(s.data, x))
				return
			}
		}
		notFound(w)
		return
	}
	if id, ok := strings.CutPrefix(path, "user/"); ok {
		for _, x := range s.data.Devices {
			if x.ID == id {
				v := view{CSRF: sess.csrf, Data: s.data, Device: &x, Here: path, Sub: "https://" + s.data.Domain + "/s/" + x.Token}
				v.SubQR = qr(v.Sub)
				v.Tab = "users"
				v.Switches = switches(s.data, x)
				v.Clients = clientViews(s.clients.of(x.ID))
				// Each profile is shown under the switch of its protocol.
				add := func(protocol string, l link) {
					for i := range v.Switches {
						if v.Switches[i].ID == protocol {
							v.Switches[i].Links = append(v.Switches[i].Links, linkView{l.Title, l.URL, qr(l.URL)})
						}
					}
				}
				for _, l := range links(s.data, x) {
					for id, tag := range protocolTags {
						if tag == l.Title {
							add(id, l)
						}
					}
				}
				for _, l := range tgLinks(s.data, x) {
					add("tg", l)
				}
				if a := s.data.AWG; a != nil && awgReady() && s.data.Offers(x, "awg") && x.Num != 0 {
					v.AWGConf = awgClientConfig(s.data, x)
					v.AWGQR = qr(v.AWGConf)
				}
				s.show(w, r, v)
				return
			}
		}
		notFound(w)
		return
	}
	if !isTab(path) {
		path = ""
	}
	s.main(w, r, sess, path, "")
}

func (s *server) main(w http.ResponseWriter, r *http.Request, sess session, tab, errText string) {
	active := func(unit string) bool { return exec.Command("systemctl", "is-active", "--quiet", unit).Run() == nil }
	status := "не работает"
	switch xray, hy := active("vpnpanel-xray"), !hy2Ready() || !s.data.On("hy2") || active("vpnpanel-hy2"); {
	case xray && hy:
		status = "работает"
	case xray:
		status = "без Hysteria"
	}
	if s.data.Paused {
		status = "выключен"
	}
	var services []service
	if tab == "protocols" {
		add := func(id, name, about string, running bool) {
			on := s.data.Enabled(id)
			services = append(services, service{ID: id, Name: name, About: about, On: on, OK: s.data.On(id) && running})
		}
		x := active("vpnpanel-xray")
		add("xhttp", "VLESS + XHTTP + REALITY", "основной профиль, TCP 443", x)
		add("vision", "VLESS + Vision + REALITY", "запасной профиль, TCP 443", x)
		add("hy2", "Hysteria 2", fmt.Sprintf("UDP %d", s.data.HyPort()), hy2Ready() && active("vpnpanel-hy2"))
		if s.data.AWG != nil && awgReady() {
			_, e := os.Stat(filepath.Join(sysNet, awgIface))
			add("awg", "AmneziaWG "+s.data.AWG.Version, fmt.Sprintf("UDP %d", s.data.AWG.Port), e == nil)
		} else {
			services = append(services, service{ID: "awg", Name: "AmneziaWG", Absent: true})
		}
		if s.data.tgOn() {
			t := active("vpnpanel-telemt") && active("nginx")
			add("tgweb", "Telegram web proxy", s.data.TgWeb+", TCP 443", t)
			add("tgtls", "MTProto Fake TLS", s.data.TgTLS+", TCP 443", t)
		} else {
			services = append(services, service{ID: "tg", Name: "Прокси для Telegram", Absent: true})
		}
	}
	notice := ""
	if tab == "settings" && r.URL.Query().Has("changed") {
		notice = "Пароль изменён. Другие входы в панель завершены."
	}
	var content siteContent
	var certs []certView
	if tab == "site" {
		content = loadContent(s.dir, r.URL.Query().Get("template"))
		for _, name := range []string{s.data.Domain, s.data.TgWeb, s.data.TgTLS} {
			if name != "" {
				certs = append(certs, certificate(name))
			}
		}
		if r.Method == http.MethodGet && r.URL.Query().Has("done") {
			notice = "Готово."
		}
	}
	var found versions
	if tab == "settings" {
		found = s.data.versions()
	}
	s.show(w, r, view{Versions: found, AWGReady: awgReady(), Site: content, Templates: siteTemplates, Layouts: siteLayouts, Motifs: siteMotifs, Certs: certs, Notice: notice, Modes: xhttpModes, Services: services, CSRF: sess.csrf, Data: s.data, Error: errText, Status: status, Tab: tab, Here: tab,
		Log: tail("/var/log/vpnpanel/xray-error.log"), Fingerprints: fingerprints})
}

func tail(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > 8192 {
		f.Seek(-8192, io.SeekEnd)
	}
	b, _ := io.ReadAll(f)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.Join(lines[max(0, len(lines)-15):], "\n")
}

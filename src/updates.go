package main

// Versions of the panel and its parts, shown in the settings. What is installed
// is asked here; what is newest is found out by maintain.sh, run by the helper.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// release is the version of this build; CHANGELOG.md starts with the same.
const release = "0.118.0"

type component struct {
	Name, Have, Latest, Group string
}

// New tells whether there is something to update to.
func (c component) New() bool {
	switch {
	case c.Latest == "" || c.Have == "":
		return false
	case c.Group == "system": // apt versions: its candidate differs only when newer
		return c.Latest != c.Have
	}
	return newer(c.Latest, c.Have)
}

// short drops the revision a distribution adds to the version of a package.
func short(v string) string {
	v, _, _ = strings.Cut(v, "-")
	return v
}

func (c component) Shown() string { return short(c.Have) }

// Next names what there is to update to; a new revision keeps the number.
func (c component) Next() string {
	if short(c.Latest) == short(c.Have) {
		return "исправления"
	}
	return short(c.Latest)
}

type versions struct {
	Target string
	Notes  string

	List    []component
	Checked string // when, empty: never
	Modules bool   // something to update in the group
	System  bool
	Panel   bool
}

// newer compares dotted numbers.
func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(x), len(y)) {
		var n, m int
		if i < len(x) {
			n, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			m, _ = strconv.Atoi(y[i])
		}
		if n != m {
			return n > m
		}
	}
	return false
}

var versionRe = regexp.MustCompile(`[0-9]+(\.[0-9]+)+`)

// versionIn picks the version out of what a program says about itself.
func versionIn(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(l, "Version:"); ok {
			return versionRe.FindString(rest) // Hysteria draws a banner first
		}
	}
	return versionRe.FindString(out)
}

// asked runs a program and returns its version, empty when it is not there.
var asked = func(name string, arg string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, arg).CombinedOutput()
	if err != nil {
		return ""
	}
	return versionIn(string(out))
}

type versionCache struct {
	fields map[string][]string
	notes  []string
}

func readVersions() versionCache {
	c := versionCache{fields: make(map[string][]string)}
	b, _ := os.ReadFile(filepath.Join(taskDir, "versions"))
	for _, line := range strings.Split(string(b), "\n") {
		if note, ok := strings.CutPrefix(line, "note "); ok {
			c.notes = append(c.notes, note)
		} else if f := strings.Fields(line); len(f) > 1 {
			c.fields[f[0]] = f[1:]
		}
	}
	return c
}

func (c versionCache) value(id string, i int) string {
	if f := c.fields[id]; i < len(f) && f[i] != "-" {
		return f[i]
	}
	return ""
}

var releaseNumber = regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+)?package main

// Versions of the panel and its parts, shown in the settings. What is installed
// is asked here; what is newest is found out by maintain.sh, run by the helper.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// release is the version of this build; CHANGELOG.md starts with the same.
const release = "0.118.0"

type component struct {
	Name, Have, Latest, Group string
}

// New tells whether there is something to update to.
func (c component) New() bool {
	switch {
	case c.Latest == "" || c.Have == "":
		return false
	case c.Group == "system": // apt versions: its candidate differs only when newer
		return c.Latest != c.Have
	}
	return newer(c.Latest, c.Have)
}

// short drops the revision a distribution adds to the version of a package.
func short(v string) string {
	v, _, _ = strings.Cut(v, "-")
	return v
}

func (c component) Shown() string { return short(c.Have) }

// Next names what there is to update to; a new revision keeps the number.
func (c component) Next() string {
	if short(c.Latest) == short(c.Have) {
		return "исправления"
	}
	return short(c.Latest)
}

type versions struct {
	Target string
	Notes  string

	List    []component
	Checked string // when, empty: never
	Modules bool   // something to update in the group
	System  bool
	Panel   bool
}

// newer compares dotted numbers.
func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(x), len(y)) {
		var n, m int
		if i < len(x) {
			n, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			m, _ = strconv.Atoi(y[i])
		}
		if n != m {
			return n > m
		}
	}
	return false
}

var versionRe = regexp.MustCompile(`[0-9]+(\.[0-9]+)+`)

// versionIn picks the version out of what a program says about itself.
func versionIn(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(l, "Version:"); ok {
			return versionRe.FindString(rest) // Hysteria draws a banner first
		}
	}
	return versionRe.FindString(out)
}

// asked runs a program and returns its version, empty when it is not there.
var asked = func(name string, arg string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, arg).CombinedOutput()
	if err != nil {
		return ""
	}
	return versionIn(string(out))
}

)

func (c versionCache) panel() string {
	if v := c.value("panel", 0); releaseNumber.MatchString(v) {
		return v
	}
	return ""
}

func (c versionCache) available() bool {
	if newer(c.panel(), release) {
		return true
	}
	for _, id := range []string{"xray", "hysteria", "telemt"} {
		if have := c.value(id, 1); have != "" && newer(c.value(id, 0), have) {
			return true
		}
	}
	for _, id := range []string{"nginx", "certbot"} {
		if (component{id, c.value(id, 0), c.value(id, 1), "system"}).New() {
			return true
		}
	}
	return false
}

func (d *Data) versions() versions {
	cache := readVersions()
	value := cache.value
	var v versions
	add := func(c component) {
		v.List = append(v.List, c)
		switch {
		case !c.New():
		case c.Group == "modules":
			v.Modules = true
		case c.Group == "system":
			v.System = true
		default:
			v.Panel = true
		}
	}
	add(component{"Xray", asked(xrayBin(), "version"), value("xray", 0), "modules"})
	if have := asked("/usr/local/bin/hysteria", "version"); have != "" {
		add(component{"Hysteria 2", have, value("hysteria", 0), "modules"})
	}
	if have := asked("/usr/local/bin/telemt", "--version"); have != "" {
		add(component{"telemt", have, value("telemt", 0), "modules"})
	}
	// System packages keep the version of the distribution, as apt writes it.
	system := func(name, id, program, arg string) {
		have := value(id, 0)
		if have == "" {
			have = asked(program, arg)
			add(component{name, have, "", "system"})
			return
		}
		add(component{name, have, value(id, 1), "system"})
	}
	system("nginx", "nginx", "nginx", "-v")
	system("certbot", "certbot", "certbot", "--version")
	// A check made before 0.30 left a plain beta number, which is no version.
	v.Target = cache.panel()
	add(component{"Панель", release, v.Target, "panel"})
	if v.Panel {
		v.Notes = strings.Join(cache.notes, "\n")
	}
	if t, err := strconv.ParseInt(value("checked", 0), 10, 64); err == nil {
		v.Checked = time.Unix(t, 0).In(d.zone()).Format("02.01.2006 15:04")
	}
	return v
}

var taskTitles = map[string]string{
	"net": "настройка портов", "hysteria install": "установка Hysteria 2", "hysteria": "установка Hysteria 2", "awg install": "установка AmneziaWG", "awg": "установка AmneziaWG", "web": "перезапуск веб-сервера",
	"telegram": "прокси Telegram", "maintain check": "проверка версий", "maintain key": "ключ репозитория",
	"maintain modules": "обновление модулей", "maintain system": "обновление пакетов", "maintain panel": "обновление панели",
	"maintain restart": "перезапуск служб",
}

func (t task) Title() string {
	if s := taskTitles[t.Name]; s != "" {
		return s
	}
	return t.Name
}

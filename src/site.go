package main

// The public website: templates with the owner's texts, an uploaded ZIP,
// and the state of the certificates.

import (
	"archive/zip"
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var libSite = "/usr/local/lib/vpnpanel/site"

const (
	maxUpload   = 20 << 20
	maxUnpacked = 50 << 20
	maxFiles    = 1000
)

var siteExt = []string{".html", ".htm", ".css", ".js", ".json", ".txt", ".xml", ".svg", ".png", ".jpg", ".jpeg",
	".gif", ".webp", ".avif", ".ico", ".woff", ".woff2", ".pdf", ".webmanifest", ".mp4", ".webm"}

type siteTemplate struct {
	ID, Title string
	css       string
	Content   siteContent
}

type siteContent struct {
	Template string `json:"template"`
	Name     string `json:"name"`
	Tagline  string `json:"tagline"`
	About    string `json:"about"`
	// Entries are separated by a line "---"; the first line of each is its title.
	Entries string `json:"entries"`
}

const baseCSS = `*{box-sizing:border-box}body{margin:0;line-height:1.65}header,main,footer{max-width:62rem;margin:0 auto;padding:1.2rem}
header{display:flex;justify-content:space-between;align-items:baseline;flex-wrap:wrap;gap:.5rem}a{color:var(--a)}.logo{font-size:1.4rem;text-decoration:none;font-weight:700}nav a{margin-left:1rem}
.grid{display:grid;gap:1.4rem;grid-template-columns:repeat(auto-fill,minmax(17rem,1fr))}.card{border-radius:10px;overflow:hidden;background:var(--c)}.card a{display:block;color:inherit;text-decoration:none}
.card h2{margin:.8rem 1rem .3rem;font-size:1.15rem}.card p{margin:.3rem 1rem 1rem}.art{display:block;width:100%;height:auto}.post{max-width:40rem;margin:0 auto}.post .art{border-radius:10px;margin:1.2rem 0}footer{opacity:.6;font-size:.9rem;margin-top:2rem}`

var siteTemplates = []siteTemplate{
	{"notes", "Заметки", `:root{--a:#7a4b24;--c:#fff}body{font:17px/1.65 Georgia,serif;background:#faf8f4;color:#26231f}header{border-bottom:1px solid #ddd6c9}.card{border:1px solid #e6dfd2}`,
		siteContent{"notes", "Записная книжка", "Короткие заметки о доме и увлечениях", "Здесь собраны практические записи для себя и знакомых. Без регистрации и рекламы.",
			"Кофе в обычной воронке\nРовный вкус получается, если помол не меняется от раза к разу, а вода чуть остыла после кипения.\n---\nПолив комнатных растений\nРасписание по дням недели работает хуже, чем палец в грунте.\n---\nПорядок на столе\nКаждый вечер убирайте только то, что не понадобится утром."}},
	{"workshop", "Мастерская", `:root{--a:#f0b35a;--c:#23272d}body{font:16px/1.65 system-ui,sans-serif;background:#181b20;color:#e8e4dc}header{border-bottom:2px solid #f0b35a}.card{border:1px solid #333a43}`,
		siteContent{"workshop", "Домашняя мастерская", "Ремонт и поделки своими руками", "Небольшой дневник мастерской: что чинили, из чего делали и какие ошибки не стоит повторять.",
			"Уход за цепью велосипеда\nЧистая цепь служит дольше и не шумит. Смазку наносите на ролики и стирайте лишнее.\n---\nПолка из одной доски\nРазметьте всё заранее и сверлите направляющие отверстия, тогда торцы не треснут.\n---\nЗаточка кухонного ножа\nДва камня и постоянный угол важнее дорогого набора."}},
	{"guide", "Справочник", `:root{--a:#0b6bcb;--c:#f6f9fc}body{font:16px/1.65 system-ui,sans-serif;background:#fff;color:#1c2733}header{border-bottom:1px solid #dbe4ee}.grid{grid-template-columns:1fr;max-width:44rem}.art{display:none}.card{border-left:4px solid #0b6bcb}`,
		siteContent{"guide", "Памятки", "Простые инструкции на каждый день", "Краткие памятки, чтобы не искать одно и то же заново.",
			"Резервная копия фотографий\nДержите две копии на разных носителях и раз в полгода проверяйте, что они открываются.\n---\nЧто взять в однодневный поход\nВода, перекус, дождевик, заряженный телефон и пластырь.\n---\nКак читать этикетку\nСостав перечислен по убыванию: что стоит первым, того и больше."}},
}

func templateByID(id string) (siteTemplate, bool) {
	for _, t := range siteTemplates {
		if t.ID == id {
			return t, true
		}
	}
	return siteTemplate{}, false
}

var sitePage = template.Must(template.New("s").Parse(`<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}}</title>
<meta name="description" content="{{.Desc}}">
<link rel="icon" href="/favicon.svg" type="image/svg+xml">
<link rel="stylesheet" href="/style.css">
</head>
<body>
<header><a class="logo" href="/">{{.Name}}</a><nav><a href="/">Главная</a> <a href="/about.html">О сайте</a></nav></header>
<main>
{{if .Cards}}<h1>{{.Tagline}}</h1><div class="grid">{{range .Cards}}<article class="card"><a href="{{.URL}}">{{.Art}}<h2>{{.Title}}</h2><p>{{.Lead}}</p></a></article>{{end}}</div>
{{else}}<article class="post"><h1>{{.Heading}}</h1>{{.Art}}{{range .Text}}<p>{{.}}</p>{{end}}</article>{{end}}
</main>
<footer>{{.Name}}. {{.Tagline}}.</footer>
</body>
</html>
`))

type siteCard struct {
	URL, Title, Lead string
	Art              template.HTML
}

type sitePageData struct {
	Title, Desc, Name, Tagline, Heading string
	Art                                 template.HTML
	Text                                []string
	Cards                               []siteCard
}

// art draws a small abstract landscape, different in every generated site.
func art() template.HTML {
	hue := rand.IntN(360)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="art" viewBox="0 0 400 160" aria-hidden="true" preserveAspectRatio="xMidYMid slice"><rect width="400" height="160" fill="hsl(%d 30%% 86%%)"/>`, hue)
	for k, base := range []int{80, 115, 140} {
		fmt.Fprintf(&b, `<polygon points="0,160`)
		for x := 0; x <= 400; x += 80 {
			fmt.Fprintf(&b, " %d,%d", x, base-rand.IntN(30))
		}
		fmt.Fprintf(&b, ` 400,160" fill="hsl(%d 34%% %d%%)"/>`, (hue+14*k)%360, 68-14*k)
	}
	fmt.Fprintf(&b, `<circle cx="%d" cy="42" r="20" fill="hsl(%d 60%% 70%%)"/></svg>`, 40+rand.IntN(320), (hue+40)%360)
	return template.HTML(b.String()) // built only from numbers
}

func paragraphs(s string) (out []string) {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return
}

func buildSite(c siteContent) (map[string][]byte, error) {
	t, ok := templateByID(c.Template)
	if !ok {
		return nil, errors.New("неизвестный шаблон")
	}
	c.Name, c.Tagline = strings.TrimSpace(c.Name), strings.TrimRight(strings.TrimSpace(c.Tagline), ".")
	if c.Name == "" || c.Tagline == "" || len(c.Name) > 200 || len(c.Tagline) > 300 || len(c.About)+len(c.Entries) > 200_000 {
		return nil, errors.New("заполните название и подзаголовок (тексты не длиннее 200 КБ)")
	}
	files := map[string][]byte{
		"style.css":   []byte(baseCSS + "\n" + t.css + "\n"),
		"robots.txt":  []byte("User-agent: *\nAllow: /\n"),
		"favicon.svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="7" fill="hsl(` + fmt.Sprint(rand.IntN(360)) + ` 45% 40%)"/></svg>`),
	}
	add := func(name string, d sitePageData) error {
		d.Name, d.Tagline = c.Name, c.Tagline
		var b bytes.Buffer
		err := sitePage.Execute(&b, d)
		files[name] = b.Bytes()
		return err
	}
	var cards []siteCard
	for _, e := range strings.Split(strings.ReplaceAll(c.Entries, "\r", ""), "\n---") {
		p := paragraphs(strings.TrimLeft(e, "-"))
		if len(p) == 0 {
			continue
		}
		url := fmt.Sprintf("/notes/%d.html", len(cards)+1)
		lead, pic := "", art()
		if len(p) > 1 {
			lead = p[1]
			if r := []rune(lead); len(r) > 140 {
				lead = string(r[:140]) + "…"
			}
		}
		if err := add(url[1:], sitePageData{Title: p[0] + " | " + c.Name, Desc: lead, Heading: p[0], Art: pic, Text: p[1:]}); err != nil {
			return nil, err
		}
		cards = append(cards, siteCard{url, p[0], lead, pic})
		if len(cards) == 100 {
			break
		}
	}
	if len(cards) == 0 {
		return nil, errors.New("нужна хотя бы одна запись")
	}
	for name, d := range map[string]sitePageData{
		"index.html": {Title: c.Name, Desc: c.Tagline, Cards: cards},
		"about.html": {Title: "О сайте | " + c.Name, Desc: c.Tagline, Heading: "О сайте", Text: paragraphs(c.About)},
		"404.html":   {Title: "Страница не найдена | " + c.Name, Desc: "Страница не найдена", Heading: "Страница не найдена", Text: []string{"Возможно, запись переехала."}},
	} {
		if err := add(name, d); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// unzipSite checks an uploaded archive and returns its files. A single top
// folder is removed; links, hidden files and unknown types are not accepted.
func unzipSite(r io.ReaderAt, n int64) (map[string][]byte, error) {
	z, err := zip.NewReader(r, n)
	if err != nil {
		return nil, errors.New("это не ZIP-архив")
	}
	files, total := map[string][]byte{}, 0
	for _, f := range z.File {
		name := f.Name
		hidden := slices.ContainsFunc(strings.Split(name, "/"), func(p string) bool { return strings.HasPrefix(p, ".") && p != ".." && p != "." })
		if strings.HasSuffix(name, "/") || strings.HasPrefix(name, "__MACOSX/") || hidden {
			continue
		}
		if !filepath.IsLocal(name) || strings.Contains(name, "\\") || !f.Mode().IsRegular() {
			return nil, fmt.Errorf("недопустимый файл в архиве: %q", name)
		}
		if !slices.Contains(siteExt, strings.ToLower(filepath.Ext(name))) {
			return nil, fmt.Errorf("в архиве есть файл неподдерживаемого типа: %q", name)
		}
		if len(files) >= maxFiles {
			return nil, errors.New("в архиве слишком много файлов")
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, int64(maxUnpacked-total+1)))
		rc.Close()
		if err != nil {
			return nil, err
		}
		if total += len(b); total > maxUnpacked {
			return nil, errors.New("распакованный сайт больше 50 МБ")
		}
		files[filepath.ToSlash(filepath.Clean(name))] = b
	}
	if _, ok := files["index.html"]; !ok {
		top := ""
		for name := range files {
			dir, _, ok := strings.Cut(name, "/")
			if !ok || top != "" && dir != top {
				top = ""
				break
			}
			top = dir
		}
		stripped := map[string][]byte{}
		for name, b := range files {
			stripped[strings.TrimPrefix(name, top+"/")] = b
		}
		files = stripped
	}
	if _, ok := files["index.html"]; !ok {
		return nil, errors.New("в архиве нет index.html")
	}
	if _, ok := files["404.html"]; !ok {
		files["404.html"] = []byte("<!doctype html><meta charset=\"utf-8\"><title>404</title><h1>404</h1><p><a href=\"/\">На главную</a></p>\n")
	}
	return files, nil
}

func readSite(dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)] = b
		return err
	})
	return files, err
}

// writeFiles replaces the contents of dir; the directory itself stays.
func writeFiles(dir string, files map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	old, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range old {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	for name, b := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// replaceSite keeps one previous version so a change can be undone.
func replaceSite(dataDir string, files map[string][]byte) error {
	now, err := readSite(siteDir)
	if err != nil {
		return fmt.Errorf("не читается сайт (запустите update.sh): %w", err)
	}
	if err := writeFiles(filepath.Join(dataDir, "site.prev"), now); err != nil {
		return err
	}
	if err := writeFiles(siteDir, files); err != nil {
		writeFiles(siteDir, now)
		return err
	}
	return nil
}

func loadContent(dataDir, id string) siteContent {
	var c siteContent
	if b, err := os.ReadFile(filepath.Join(dataDir, "site.json")); err == nil {
		json.Unmarshal(b, &c)
	}
	if t, ok := templateByID(id); ok && c.Template != id {
		return t.Content
	}
	if _, ok := templateByID(c.Template); !ok {
		return siteTemplates[0].Content
	}
	return c
}

type certView struct {
	Name, Text string
	OK         bool
}

var certAddr = siteAddr

// certificate asks the local web server which certificate it serves for name.
func certificate(name string) certView {
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 2 * time.Second}, "tcp", certAddr, &tls.Config{ServerName: name})
	if err != nil {
		return certView{name, "нет действующего сертификата или веб-сервер не отвечает", false}
	}
	defer conn.Close()
	c := conn.ConnectionState().PeerCertificates[0]
	days := int(time.Until(c.NotAfter).Hours() / 24)
	return certView{name, fmt.Sprintf("действует до %s (ещё %d дн.), выдал %s", c.NotAfter.Format("02.01.2006"), days, c.Issuer.CommonName), days > 7}
}

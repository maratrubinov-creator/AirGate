package main

// The site generator. Ten layouts; palette, fonts, class names, file names and
// drawings are chosen anew from a seed, so that two sites do not share a look.
// No script, no outside resources, and search engines are asked to stay away.

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
)

type siteChoice struct{ ID, Title string }

type siteLayout struct {
	ID, Title string
	art       bool   // entries carry a drawing on the home page
	home      string // markup of the home page
	css       string // §name is a class, renamed for every site
}

const homeItems = `<h1>{{.Tagline}}</h1><div class="{{c "items"}}">{{range .Cards}}<article class="{{c "item"}}"><a href="{{.URL}}">{{.Art}}<div><h2>{{.Title}}</h2><p>{{.Lead}}</p></div></a></article>{{end}}</div>`

var siteLayouts = []siteLayout{
	{"list", "Лента", true, homeItems,
		`.§item{border-bottom:1px solid var(--line)}.§item a{display:grid;grid-template-columns:9rem 1fr;gap:1.2rem;align-items:center;padding:1.2rem 0}.§item h2{margin:0 0 .3rem}.§item p{margin:0}.§item .§art{height:6rem;border-radius:var(--r)}
@media(max-width:34rem){.§item a{grid-template-columns:1fr}}`},
	{"grid", "Плитка", true, homeItems,
		`.§items{display:grid;gap:1.4rem;grid-template-columns:repeat(auto-fill,minmax(16rem,1fr))}.§item{background:var(--card);border:1px solid var(--line);border-radius:var(--r);overflow:hidden}.§item .§art{height:9rem}.§item div{padding:.2rem 1rem 1rem}.§item h2{font-size:1.15rem}`},
	{"lead", "Журнал", true,
		`{{with index .Cards 0}}<article class="{{c "first"}}"><a href="{{.URL}}">{{.Art}}<h1>{{.Title}}</h1><p>{{.Lead}}</p></a></article>{{end}}<p class="{{c "kicker"}}">{{.Tagline}}</p><div class="{{c "items"}}">{{range $i, $x := .Cards}}{{if $i}}<article class="{{c "item"}}"><a href="{{$x.URL}}"><h2>{{$x.Title}}</h2><p>{{$x.Lead}}</p></a></article>{{end}}{{end}}</div>`,
		`.§first .§art{height:18rem;border-radius:var(--r)}.§first h1{font-size:2.4rem;margin:1rem 0 .2rem}.§kicker{border-top:3px double var(--line);border-bottom:3px double var(--line);padding:.6rem 0;text-align:center;font-style:italic;margin:2rem 0}.§items{columns:3 15rem;column-gap:2rem;column-rule:1px solid var(--line)}.§item{break-inside:avoid;margin-bottom:1.4rem}.§item h2{font-size:1.1rem;margin:0}`},
	{"side", "Боковая колонка", true, homeItems,
		`@media(min-width:52rem){body{display:grid;grid-template-columns:17rem 1fr;grid-template-rows:1fr auto;min-height:100vh}.§top{grid-row:1/3;display:block;background:var(--card);border-right:1px solid var(--line);margin:0;padding:2rem 1.4rem}.§top nav a{display:block;margin:.5rem 0}main,footer{width:100%}}
.§item{margin-bottom:2.4rem}.§item .§art{height:8rem;border-radius:var(--r);margin-bottom:.6rem}.§item h2{margin:.2rem 0}`},
	{"toc", "Оглавление", false, homeItems,
		`h1{font-size:2.6rem;max-width:22ch}.§items{counter-reset:n;display:grid;gap:0 3rem;grid-template-columns:repeat(auto-fit,minmax(18rem,1fr))}.§item{counter-increment:n;border-top:1px solid var(--line)}.§item a{display:grid;grid-template-columns:3.5rem 1fr;padding:1rem 0}.§item a:before{content:counter(n,decimal-leading-zero);font-size:1.9rem;color:var(--a)}.§item h2{font-size:1.15rem;margin:.2rem 0}.§item p{margin:0;opacity:.75}`},
	{"timeline", "Хронология", true, homeItems,
		`.§items{position:relative;padding-left:2rem;border-left:2px solid var(--line)}.§item{position:relative;margin-bottom:2rem}.§item:before{content:"";position:absolute;left:-2.45rem;top:.4rem;width:.8rem;height:.8rem;border-radius:50%;background:var(--a)}.§item .§art{height:5rem;max-width:18rem;border-radius:var(--r)}.§item h2{margin:.4rem 0 .2rem}
@media(min-width:52rem){.§items{border:0;padding:0}.§items:before{content:"";position:absolute;left:50%;top:0;bottom:0;border-left:2px solid var(--line)}.§item{width:45%}.§item:nth-child(even){margin-left:55%}.§item:before{left:auto;right:-11.7%}.§item:nth-child(even):before{left:-11.7%;right:auto}}`},
	{"mosaic", "Мозаика", true,
		`<p class="{{c "kicker"}}">{{.Tagline}}</p><div class="{{c "items"}}">{{range .Cards}}<article class="{{c "item"}}"><a href="{{.URL}}">{{.Art}}<h2>{{.Title}}</h2></a></article>{{end}}</div>`,
		`.§kicker{font-size:1.4rem}.§items{display:grid;gap:.5rem;grid-template-columns:repeat(3,1fr);grid-auto-flow:dense}.§item{position:relative;min-height:11rem;border-radius:var(--r);overflow:hidden}.§item:nth-child(4n+1){grid-column:span 2}.§item .§art{position:absolute;inset:0;width:100%;height:100%}.§item h2{position:absolute;left:0;right:0;bottom:0;margin:0;padding:.7rem .9rem;font-size:1.05rem;background:var(--card)}
@media(max-width:40rem){.§items{grid-template-columns:1fr}.§item:nth-child(4n+1){grid-column:auto}}`},
	{"handbook", "Справочник", false,
		`<h1>{{.Tagline}}</h1><div class="{{c "book"}}"><nav class="{{c "index"}}">{{range $i, $x := .Cards}}<a href="#p{{$i}}">{{$x.Title}}</a>{{end}}</nav><div>{{range $i, $x := .Cards}}<section id="p{{$i}}" class="{{c "item"}}"><h2>{{$x.Title}}</h2><p>{{$x.Lead}}</p><a class="{{c "more"}}" href="{{$x.URL}}">{{$.More}} →</a></section>{{end}}</div></div>`,
		`.§book{display:grid;gap:2rem;grid-template-columns:minmax(0,1fr)}.§index a{display:block;padding:.4rem .7rem;border-left:3px solid var(--line)}.§index a:hover{border-color:var(--a)}.§item{background:var(--card);border:1px solid var(--line);border-radius:var(--r);padding:0 1.2rem 1.2rem;margin-bottom:1rem}
@media(min-width:48rem){.§book{grid-template-columns:15rem minmax(0,1fr)}.§index{position:sticky;top:1rem;align-self:start}}`},
	{"minimal", "Минимализм", false,
		`<div class="{{c "banner"}}">{{.Banner}}</div><h1>{{.Tagline}}</h1><ul class="{{c "items"}}">{{range .Cards}}<li class="{{c "item"}}"><a href="{{.URL}}">{{.Title}}</a><p>{{.Lead}}</p></li>{{end}}</ul>`,
		`.§top{display:block;text-align:center}.§top nav a{margin:0 .6rem}main{max-width:38rem;text-align:center}.§banner .§art{height:11rem;border-radius:var(--r)}.§items{list-style:none;padding:0}.§item{margin:2rem 0}.§item>a{font-size:1.3rem;text-decoration:underline;text-underline-offset:.25em}.§item p{opacity:.75}footer{text-align:center}`},
	{"zigzag", "Чередование", true, homeItems,
		`h1{text-align:center;margin-bottom:2.5rem}.§item a{display:grid;gap:2rem;grid-template-columns:1fr 1fr;align-items:center;margin-bottom:3rem}.§item .§art{height:12rem;border-radius:var(--r)}.§item:nth-child(even) .§art{order:2}
@media(max-width:40rem){.§item a{grid-template-columns:1fr;gap:.5rem}.§item:nth-child(even) .§art{order:0}}`},
}

const siteBaseCSS = `*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--text);font-family:var(--font);line-height:1.65;font-size:17px}h1,h2{font-family:var(--head);line-height:1.25}a{color:var(--a);text-decoration:none}.§item a,.§first a{color:inherit}
.§top,main,footer{max-width:66rem;margin:0 auto;padding:1.2rem;width:100%}.§top{display:flex;justify-content:space-between;align-items:baseline;flex-wrap:wrap;gap:.6rem}.§brand{font:700 1.45rem var(--head);color:var(--text)}.§top nav a{margin-right:1.1rem}footer{opacity:.65;font-size:.9rem;margin-top:2rem;border-top:1px solid var(--line)}
.§art{display:block;width:100%}.§post{max-width:40rem;margin:0 auto}.§post .§art{height:13rem;border-radius:var(--r);margin:1.2rem 0}.§next{margin-top:2.5rem;border-top:1px solid var(--line)}.§next a{display:block;margin:.4rem 0}`

var siteMotifs = []siteChoice{{"hills", "Пейзажи"}, {"shapes", "Геометрия"}, {"leaves", "Растения"}, {"waves", "Волны"}, {"city", "Дома"}, {"drawing", "Чертежи"}}

var siteFonts = []struct{ text, head string }{
	{`system-ui,sans-serif`, `system-ui,sans-serif`},
	{`Georgia,serif`, `Georgia,serif`},
	{`system-ui,sans-serif`, `Georgia,serif`},
	{`"Palatino Linotype",Palatino,serif`, `"Trebuchet MS",sans-serif`},
	{`Verdana,sans-serif`, `Cambria,Georgia,serif`},
	{`Cambria,Georgia,serif`, `"Segoe UI",system-ui,sans-serif`},
}

// design is everything chosen from the seed.
type design struct {
	r     *rand.Rand
	hue   int
	dark  bool
	motif string
	names map[string]string
}

func pick[T any](r *rand.Rand, from ...T) T { return from[r.IntN(len(from))] }

// class gives the same made-up name every time it is asked for one part.
func (d *design) class(part string) string {
	if d.names[part] == "" {
		for {
			n := ""
			for range 2 + d.r.IntN(2) {
				n += string("bdfgklmnprstvz"[d.r.IntN(14)]) + string("aeiou"[d.r.IntN(5)])
			}
			if !slices.Contains(mapValues(d.names), n) {
				d.names[part] = n
				break
			}
		}
	}
	return d.names[part]
}

func mapValues(m map[string]string) (out []string) {
	for _, v := range m {
		out = append(out, v)
	}
	return
}

var classRe = regexp.MustCompile(`§([a-z]+)`)

func (d *design) css(layout siteLayout) []byte {
	h := d.hue
	second := (h + pick(d.r, 25, 160, 200, 320)) % 360
	colors := fmt.Sprintf("--bg:hsl(%d 25%% 97%%);--card:hsl(%d 30%% 99%%);--text:hsl(%d 20%% 14%%);--line:hsl(%d 18%% 85%%);--a:hsl(%d 55%% 28%%)", h, h, h, h, second)
	if d.dark {
		colors = fmt.Sprintf("--bg:hsl(%d 15%% 11%%);--card:hsl(%d 15%% 15%%);--text:hsl(%d 15%% 90%%);--line:hsl(%d 14%% 27%%);--a:hsl(%d 60%% 72%%)", h, h, h, h, second)
	}
	font := pick(d.r, siteFonts...)
	root := fmt.Sprintf(":root{%s;--font:%s;--head:%s;--r:%dpx}\n", colors, font.text, font.head, pick(d.r, 0, 3, 8, 14, 22))
	// The class names were given out while the pages were written.
	return []byte(root + classRe.ReplaceAllStringFunc(siteBaseCSS+"\n"+layout.css+"\n", func(m string) string {
		return d.class(strings.TrimPrefix(m, "§"))
	}))
}

// art draws a small picture in the colours of the site.
func (d *design) art() template.HTML {
	r, hue := d.r, d.hue
	var b strings.Builder
	color := func(k, light int) string {
		if d.dark {
			light = 100 - light - 10
		}
		return fmt.Sprintf("hsl(%d 34%% %d%%)", (hue+k)%360, light)
	}
	f := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	f(`<svg class="%s" viewBox="0 0 400 160" aria-hidden="true" preserveAspectRatio="xMidYMid slice"><rect width="400" height="160" fill="%s"/>`, d.class("art"), color(0, 86))
	switch d.motif {
	case "shapes":
		for i := range 9 {
			x, y, s := r.IntN(380), r.IntN(140), 18+r.IntN(50)
			if i%2 == 0 {
				f(`<circle cx="%d" cy="%d" r="%d" fill="%s" opacity=".75"/>`, x, y, s/2, color(20*i, 55))
			} else {
				f(`<rect x="%d" y="%d" width="%d" height="%d" transform="rotate(%d %d %d)" fill="%s" opacity=".7"/>`, x, y, s, s, r.IntN(90), x, y, color(25*i, 62))
			}
		}
	case "leaves":
		for i := range 5 {
			x, top := 35+i*80+r.IntN(30), 20+r.IntN(50)
			f(`<path d="M%d 160Q%d 100 %d %d" fill="none" stroke="%s" stroke-width="3"/>`, x, x-15+r.IntN(30), x, top, color(10, 38))
			for y := top; y < 140; y += 22 {
				for _, side := range []int{-1, 1} {
					f(`<ellipse cx="%d" cy="%d" rx="15" ry="6" transform="rotate(%d %d %d)" fill="%s"/>`, x+13*side, y, -30*side, x+13*side, y, color(r.IntN(40), 45+r.IntN(20)))
				}
			}
		}
	case "waves":
		for i := range 5 {
			y, h := 40+i*24, 10+r.IntN(24)
			f(`<path d="M0 %d`, y)
			for x := 0; x < 400; x += 100 {
				f(` Q%d %d %d %d T%d %d`, x+25, y-h, x+50, y, x+100, y)
			}
			f(` V160 H0Z" fill="%s" opacity=".7"/>`, color(12*i, 72-9*i))
		}
	case "city":
		for x := 0; x < 400; {
			w, h := 28+r.IntN(40), 45+r.IntN(95)
			f(`<rect x="%d" y="%d" width="%d" height="%d" fill="%s"/>`, x, 160-h, w, h, color(r.IntN(50), 35+r.IntN(30)))
			for wy := 170 - h; wy < 150; wy += 16 {
				for wx := x + 6; wx < x+w-8; wx += 13 {
					if r.IntN(3) > 0 {
						f(`<rect x="%d" y="%d" width="6" height="8" fill="%s"/>`, wx, wy, color(45, 82))
					}
				}
			}
			x += w + 3
		}
	case "drawing":
		for x := 20; x < 400; x += 20 {
			f(`<path d="M%d 0V160" stroke="%s" stroke-width=".5"/>`, x, color(0, 70))
		}
		for y := 20; y < 160; y += 20 {
			f(`<path d="M0 %dH400" stroke="%s" stroke-width=".5"/>`, y, color(0, 70))
		}
		for range 4 {
			x, y, s := 40+r.IntN(300), 30+r.IntN(80), 15+r.IntN(35)
			f(`<circle cx="%d" cy="%d" r="%d" fill="none" stroke="%s" stroke-width="2"/><path d="M%d %dh%dv%dz" fill="none" stroke="%s" stroke-width="2"/>`,
				x, y, s, color(30, 35), x, y, s*2, s, color(60, 40))
		}
	default: // hills
		for k, base := range []int{80, 115, 140} {
			f(`<polygon points="0,160`)
			for x := 0; x <= 400; x += 80 {
				f(" %d,%d", x, base-r.IntN(30))
			}
			f(` 400,160" fill="%s"/>`, color(14*k, 68-14*k))
		}
		f(`<circle cx="%d" cy="42" r="20" fill="%s"/>`, 40+r.IntN(320), color(40, 70))
	}
	f(`</svg>`)
	return template.HTML(b.String()) // built only from numbers and made-up names
}

var translit = strings.NewReplacer("а", "a", "б", "b", "в", "v", "г", "g", "д", "d", "е", "e", "ё", "e", "ж", "zh", "з", "z", "и", "i", "й", "y",
	"к", "k", "л", "l", "м", "m", "н", "n", "о", "o", "п", "p", "р", "r", "с", "s", "т", "t", "у", "u", "ф", "f", "х", "h", "ц", "ts", "ч", "ch",
	"ш", "sh", "щ", "sch", "ъ", "", "ы", "y", "ь", "", "э", "e", "ю", "yu", "я", "ya")

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slug turns a title into a file name nobody has taken yet.
func slug(title string, taken map[string]bool) string {
	s := strings.Trim(notSlug.ReplaceAllString(translit.Replace(strings.ToLower(title)), "-"), "-")
	if len(s) > 48 {
		s = strings.TrimRight(s[:48], "-")
	}
	if s == "" {
		s = "page"
	}
	name := s
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s-%d", s, i)
	}
	taken[name] = true
	return name
}

type siteCard struct {
	URL, Title, Lead string
	Art              template.HTML
}

type sitePageData struct {
	Title, Desc, Name, Tagline, Heading, CSS, About string
	Home, AboutName, Next, More                     string
	Art, Banner                                     template.HTML
	Text                                            []string
	Cards, Others                                   []siteCard
}

const siteShell = `<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}}</title>
<meta name="description" content="{{.Desc}}">
<link rel="icon" href="/favicon.svg" type="image/svg+xml">
<link rel="stylesheet" href="{{.CSS}}">
</head>
<body>
<header class="{{c "top"}}"><a class="{{c "brand"}}" href="/">{{.Name}}</a><nav><a href="/">{{.Home}}</a> <a href="{{.About}}">{{.AboutName}}</a></nav></header>
<main>
{{if .Cards}}HOME{{else}}<article class="{{c "post"}}"><h1>{{.Heading}}</h1>{{.Art}}{{range .Text}}<p>{{.}}</p>{{end}}{{if .Others}}<nav class="{{c "next"}}"><h2>{{.Next}}</h2>{{range .Others}}<a href="{{.URL}}">{{.Title}}</a>{{end}}</nav>{{end}}</article>{{end}}
</main>
<footer>{{.Name}}. {{.Tagline}}.</footer>
</body>
</html>
`

func paragraphs(s string) (out []string) {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return
}

// buildSite makes the files of a site. The same content and seed give the same site.
func buildSite(c siteContent) (map[string][]byte, error) {
	c.Name, c.Tagline = strings.TrimSpace(c.Name), strings.TrimRight(strings.TrimSpace(c.Tagline), ".")
	if c.Name == "" || c.Tagline == "" || len(c.Name) > 200 || len(c.Tagline) > 300 || len(c.About)+len(c.Entries) > 200_000 {
		return nil, errors.New("заполните название и подзаголовок (тексты не длиннее 200 КБ)")
	}
	if c.Seed == 0 {
		c.Seed = rand.Uint32() | 1
	}
	d := &design{r: rand.New(rand.NewPCG(uint64(c.Seed), 0x5170)), names: map[string]string{}}
	// Every choice is drawn even when the owner has made it, so that changing one
	// leaves the rest of the look alone.
	d.hue, d.dark = d.r.IntN(360), d.r.IntN(4) == 0
	layout, motif := pick(d.r, siteLayouts...), pick(d.r, siteMotifs...).ID
	if i := slices.IndexFunc(siteLayouts, func(l siteLayout) bool { return l.ID == c.Layout }); i >= 0 {
		layout = siteLayouts[i]
	}
	if slices.ContainsFunc(siteMotifs, func(m siteChoice) bool { return m.ID == c.Motif }) {
		motif = c.Motif
	}
	d.motif = motif

	cssName := "/" + pick(d.r, "style", "main", "site", "base", "theme", "look") + ".css"
	aboutName := "/" + pick(d.r, "about", "info", "author", "o-sayte") + ".html"
	folder := pick(d.r, "notes", "posts", "pages", "journal", "articles", "read", "library", "texts")
	shared := sitePageData{Name: c.Name, Tagline: c.Tagline, CSS: cssName, About: aboutName,
		Home:      pick(d.r, "Главная", "Начало", "Все записи", "Содержание"),
		AboutName: pick(d.r, "О сайте", "О проекте", "Кто пишет", "Об этом месте"),
		Next:      pick(d.r, "Читать дальше", "Ещё по теме", "Другие записи", "Что ещё посмотреть"),
		More:      pick(d.r, "Читать", "Подробнее", "Открыть", "Целиком")}

	t, err := template.New("s").Funcs(template.FuncMap{"c": d.class}).Parse(strings.Replace(siteShell, "HOME", layout.home, 1))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{
		"robots.txt": []byte("User-agent: *\nDisallow: /\n"),
		"favicon.svg": fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="%d" fill="hsl(%d 45%% 40%%)"/><circle cx="%d" cy="%d" r="%d" fill="#fff"/></svg>`,
			pick(d.r, 0, 5, 9, 16), d.hue, 11+d.r.IntN(11), 11+d.r.IntN(11), 5+d.r.IntN(5)),
	}
	add := func(name string, page sitePageData) error {
		p := shared
		p.Title, p.Desc, p.Heading, p.Art, p.Banner, p.Text, p.Cards, p.Others = page.Title, page.Desc, page.Heading, page.Art, page.Banner, page.Text, page.Cards, page.Others
		var b bytes.Buffer
		err := t.Execute(&b, p)
		files[name] = b.Bytes()
		return err
	}

	var cards []siteCard
	var texts [][]string
	taken := map[string]bool{}
	for _, e := range strings.Split(strings.ReplaceAll(c.Entries, "\r", ""), "\n---") {
		p := paragraphs(strings.TrimLeft(e, "-"))
		if len(p) == 0 {
			continue
		}
		lead := ""
		if len(p) > 1 {
			lead = p[1]
			if r := []rune(lead); len(r) > 140 {
				lead = string(r[:140]) + "…"
			}
		}
		cards = append(cards, siteCard{"/" + folder + "/" + slug(p[0], taken) + ".html", p[0], lead, d.art()})
		texts = append(texts, p[1:])
		if len(cards) == 100 {
			break
		}
	}
	if len(cards) == 0 {
		return nil, errors.New("нужна хотя бы одна запись")
	}
	for i, x := range cards {
		var others []siteCard
		for k := 1; k <= 2 && k < len(cards); k++ {
			others = append(others, cards[(i+k)%len(cards)])
		}
		if err := add(x.URL[1:], sitePageData{Title: x.Title + " | " + c.Name, Desc: x.Lead, Heading: x.Title, Art: x.Art, Text: texts[i], Others: others}); err != nil {
			return nil, err
		}
	}
	home := slices.Clone(cards)
	if !layout.art {
		for i := range home {
			home[i].Art = ""
		}
	}
	for _, page := range []struct {
		name string
		data sitePageData
	}{
		{"index.html", sitePageData{Title: c.Name, Desc: c.Tagline, Cards: home, Banner: d.art()}},
		{aboutName[1:], sitePageData{Title: shared.AboutName + " | " + c.Name, Desc: c.Tagline, Heading: shared.AboutName, Text: paragraphs(c.About)}},
		{"404.html", sitePageData{Title: "Страница не найдена | " + c.Name, Desc: "Страница не найдена", Heading: "Страница не найдена", Text: []string{"Возможно, запись переехала."}}},
	} {
		if err := add(page.name, page.data); err != nil {
			return nil, err
		}
	}
	files[cssName[1:]] = d.css(layout)
	return files, nil
}

var (
	styleLink = regexp.MustCompile(`<link rel="stylesheet" href="/([a-z]+\.css)">`)
	iconLink  = regexp.MustCompile(`<link rel="icon"[^>]*>\n`)
	localHref = regexp.MustCompile(`href="/[^"]*"`)
)

// sitePreview is the home page as one document that needs nothing else. Its links
// lead nowhere: the other pages do not exist until the site is published.
func sitePreview(files map[string][]byte) []byte {
	page := iconLink.ReplaceAll(files["index.html"], nil)
	page = styleLink.ReplaceAllFunc(page, func(m []byte) []byte {
		css := files[string(styleLink.FindSubmatch(m)[1])]
		return append(append([]byte("<style>"), css...), "</style>"...)
	})
	return localHref.ReplaceAll(page, []byte(`href="#"`))
}

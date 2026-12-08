package main

// Buttons of the site tab.

import (
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"math/rand/v2"
	"net/http"
	"path/filepath"
	"strconv"
)

// siteForm reads the generator form of the site tab.
func siteForm(r *http.Request) siteContent {
	seed, _ := strconv.ParseUint(r.PostFormValue("seed"), 10, 32)
	return siteContent{r.PostFormValue("template"), r.PostFormValue("name"), r.PostFormValue("tagline"), r.PostFormValue("about"),
		r.PostFormValue("entries"), r.PostFormValue("layout"), r.PostFormValue("motif"), uint32(seed)}
}

func buildOwnSite(p *post) error {
	var err error
	c := siteForm(p.r)
	if c.Seed == 0 {
		c.Seed = rand.Uint32() | 1
	}
	if p.confirmed() {
		var files map[string][]byte
		if files, err = buildSite(c); err == nil {
			if err = replaceSite(p.s.dir, files); err == nil {
				b, _ := json.Marshal(c)
				err = writeAtomic(filepath.Join(p.s.dir, "site.json"), b, 0o600)
			}
		}
	}
	return err
}

func previewSite(p *post) error {
	p.answered = true
	h := p.w.Header()
	files, e := buildSite(siteForm(p.r))
	// The page runs nothing and may only be framed by the panel itself.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox; frame-ancestors 'self'")
	h.Set("Content-Type", "text/html; charset=utf-8")
	if e != nil {
		io.WriteString(p.w, `<!doctype html><meta charset="utf-8"><p style="font-family:sans-serif">`+template.HTMLEscapeString(e.Error()))
		return nil
	}
	p.w.Write(sitePreview(files))
	return nil
}

func uploadSite(p *post) error {
	f, head, err := p.r.FormFile("zip")
	if err != nil {
		return errors.New("выберите ZIP-архив")
	}
	defer f.Close()
	files, err := unzipSite(f, head.Size)
	if err != nil || !p.confirmed() {
		return err
	}
	return replaceSite(p.s.dir, files)
}

func restoreSite(p *post) error {
	var err error
	from := map[string]string{"previous": filepath.Join(p.s.dir, "site.prev"), "default": libSite}[p.field("from")]
	if from != "" && p.confirmed() {
		var files map[string][]byte
		if files, err = readSite(from); err != nil || files["index.html"] == nil {
			err = errors.New("такой копии сайта нет")
		} else {
			err = replaceSite(p.s.dir, files)
		}
	}
	return err
}

func restartWeb(p *post) error { return request(p.s.dir, "web") }

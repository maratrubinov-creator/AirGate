package main

// The public website: generated from the owner's texts (sitegen.go), an uploaded ZIP,
// and the state of the certificates.

import (
	"archive/zip"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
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

// siteTemplate is a set of sample texts.
type siteTemplate struct {
	ID, Title string
	Content   siteContent
}

type siteContent struct {
	Template string `json:"template"`
	Name     string `json:"name"`
	Tagline  string `json:"tagline"`
	About    string `json:"about"`
	// Entries are separated by a line "---"; the first line of each is its title.
	Entries string `json:"entries"`
	Layout  string `json:"layout,omitempty"` // empty: chosen by the seed
	Motif   string `json:"motif,omitempty"`
	Seed    uint32 `json:"seed,omitempty"` // the look; zero: a new one
}

var siteTemplates = []siteTemplate{
	{"notes", "Заметки",
		siteContent{"notes", "Записная книжка", "Короткие заметки о доме и увлечениях", "Здесь собраны практические записи для себя и знакомых. Без регистрации и рекламы.",
			"Кофе в обычной воронке\nРовный вкус получается, если помол не меняется от раза к разу, а вода чуть остыла после кипения.\n---\nПолив комнатных растений\nРасписание по дням недели работает хуже, чем палец в грунте.\n---\nПорядок на столе\nКаждый вечер убирайте только то, что не понадобится утром.", "", "", 0}},
	{"workshop", "Мастерская",
		siteContent{"workshop", "Домашняя мастерская", "Ремонт и поделки своими руками", "Небольшой дневник мастерской: что чинили, из чего делали и какие ошибки не стоит повторять.",
			"Уход за цепью велосипеда\nЧистая цепь служит дольше и не шумит. Смазку наносите на ролики и стирайте лишнее.\n---\nПолка из одной доски\nРазметьте всё заранее и сверлите направляющие отверстия, тогда торцы не треснут.\n---\nЗаточка кухонного ножа\nДва камня и постоянный угол важнее дорогого набора.", "", "", 0}},
	{"guide", "Справочник",
		siteContent{"guide", "Памятки", "Простые инструкции на каждый день", "Краткие памятки, чтобы не искать одно и то же заново.",
			"Резервная копия фотографий\nДержите две копии на разных носителях и раз в полгода проверяйте, что они открываются.\n---\nЧто взять в однодневный поход\nВода, перекус, дождевик, заряженный телефон и пластырь.\n---\nКак читать этикетку\nСостав перечислен по убыванию: что стоит первым, того и больше.", "", "", 0}},
}

func templateByID(id string) (siteTemplate, bool) {
	for _, t := range siteTemplates {
		if t.ID == id {
			return t, true
		}
	}
	return siteTemplate{}, false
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

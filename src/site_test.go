package main

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"strings"
	"testing"
)

func zipOf(t *testing.T, names ...string) (*bytes.Reader, int64) {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, n := range names {
		h := &zip.FileHeader{Name: n}
		if strings.HasPrefix(n, "link") {
			h.SetMode(fs.ModeSymlink | 0o777)
		}
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte("x"))
	}
	w.Close()
	return bytes.NewReader(b.Bytes()), int64(b.Len())
}

func TestSite(t *testing.T) {
	files, err := unzipSite(zipOf(t, "my/index.html", "my/img/a.png", "__MACOSX/x", "my/.git/config"))
	if err != nil || len(files) != 3 || files["index.html"] == nil || files["img/a.png"] == nil || files["404.html"] == nil {
		t.Fatal(files, err)
	}
	for _, bad := range [][]string{{"index.html", "../evil.html"}, {"index.html", "/etc/a.html"}, {"index.html", "a/../../b.html"},
		{"index.html", "link.html"}, {"index.html", "shell.php"}, {"about.html"}} {
		if _, err := unzipSite(zipOf(t, bad...)); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	for _, tpl := range siteTemplates {
		files, err := buildSite(tpl.Content)
		// home, about, 404, three entries, styles, icon, robots
		if err != nil || files["index.html"] == nil || files["404.html"] == nil || len(files) != 9 {
			t.Fatal(tpl.ID, len(files), err)
		}
	}
	c := siteTemplates[0].Content
	c.Name, c.Entries = `<script>x</script>`, "\"><img src=x>\ntext"
	files, err = buildSite(c)
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range files {
		if bytes.Contains(b, []byte("<script>")) || bytes.Contains(b, []byte("<img src=x>")) {
			t.Fatal("texts must be escaped", name)
		}
	}
	siteDir = t.TempDir()
	data := t.TempDir()
	os.WriteFile(siteDir+"/old.html", []byte("old"), 0o644)
	if err := replaceSite(data, files); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(siteDir + "/old.html"); err == nil {
		t.Fatal("old files stay")
	}
	prev, _ := readSite(data + "/site.prev")
	if string(prev["old.html"]) != "old" {
		t.Fatal("no previous copy")
	}
}

// Every layout and kind of drawing gives a whole site: no dead links, no script,
// no class without a style name, and the same seed gives the same files.
func TestGenerator(t *testing.T) {
	href := regexp.MustCompile(`(?:href|src)="([^"]*)"`)
	class := regexp.MustCompile(`class="([^"]*)"`)
	looks := map[string]bool{}
	for i, layout := range siteLayouts {
		c := siteTemplates[0].Content
		c.Layout, c.Motif, c.Seed = layout.ID, siteMotifs[i%len(siteMotifs)].ID, uint32(i+7)
		files, err := buildSite(c)
		if err != nil {
			t.Fatal(layout.ID, err)
		}
		again, _ := buildSite(c)
		if !maps.EqualFunc(files, again, bytes.Equal) {
			t.Fatal("not repeatable", layout.ID)
		}
		looks[string(files["index.html"])] = true
		css := ""
		for name, b := range files {
			if strings.HasSuffix(name, ".css") {
				css = string(b)
			}
		}
		if css == "" || strings.Contains(css, "§") || string(files["robots.txt"]) != "User-agent: *\nDisallow: /\n" || files["sitemap.xml"] != nil {
			t.Fatal("service files", layout.ID)
		}
		for name, b := range files {
			if !strings.HasSuffix(name, ".html") {
				continue
			}
			page := string(b)
			if strings.Contains(page, "<script") || strings.Contains(page, "http://www.w3") || strings.Contains(page, `class=""`) || strings.Contains(page, "ZgotmplZ") || strings.HasPrefix(name, "s/") {
				t.Fatal("page", layout.ID, name)
			}
			for _, m := range href.FindAllStringSubmatch(page, -1) {
				if to, ok := strings.CutPrefix(m[1], "/"); ok && to != "" && files[to] == nil {
					t.Fatal("dead link", layout.ID, name, m[1])
				} else if !ok && !strings.HasPrefix(m[1], "#p") {
					t.Fatal("outside link", layout.ID, name, m[1])
				}
			}
			for _, m := range class.FindAllStringSubmatch(page, -1) {
				if m[1] == "" || strings.Contains(m[1], "§") {
					t.Fatal("class", name)
				}
			}
		}
		preview := string(sitePreview(files))
		if !strings.Contains(preview, "<style>:root{") || strings.Contains(preview, `href="/`) {
			t.Fatal("preview", layout.ID)
		}
	}
	if len(looks) != len(siteLayouts) || len(siteLayouts) != 10 {
		t.Fatal("layouts", len(looks))
	}
	taken := map[string]bool{}
	if slug("Уход за цепью!", taken) != "uhod-za-tsepyu" || slug("Уход за цепью", taken) != "uhod-za-tsepyu-2" || slug("???", taken) != "page" {
		t.Fatal("slug", taken)
	}
}

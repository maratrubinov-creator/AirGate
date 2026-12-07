package main

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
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
		if err != nil || files["index.html"] == nil || files["notes/3.html"] == nil || files["404.html"] == nil {
			t.Fatal(tpl.ID, err)
		}
	}
	c := siteTemplates[0].Content
	c.Name, c.Entries = `<script>x</script>`, "\"><img src=x>\ntext"
	files, err = buildSite(c)
	if err != nil || bytes.Contains(files["index.html"], []byte("<script>")) || bytes.Contains(files["notes/1.html"], []byte("<img src=x>")) {
		t.Fatal("texts must be escaped")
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

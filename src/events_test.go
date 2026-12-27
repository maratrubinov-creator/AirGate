package main

import (
	"testing"
	"time"
)

func TestEventHistory(t *testing.T) {
	dir := t.TempDir()
	book := openEvents(dir)
	book.items = make([]panelEvent, 200)
	book.add("Проверка", true)
	entries := openEvents(dir).list(time.UTC)
	if len(entries) != 200 || entries[0].Message != "Проверка" || !entries[0].Failed {
		t.Fatal("event retention")
	}
	s := &server{data: NewData("example.org", "test"), dir: dir}
	if !s.diagnose()[0].Failed {
		t.Fatal("missing settings")
	}
	if save(dir, s.data) != nil || s.diagnose()[0].Failed {
		t.Fatal("unexpected warning")
	}
}

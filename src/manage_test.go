package main

import (
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestManageUsers(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XRAY_BIN", dir+"/xray")
	if err := os.WriteFile(dir+"/xray", []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := NewData("example.org", "test")
	d.Devices = []Device{{ID: "aa", Name: "Anna", UUID: newUUID(), Token: randHex(16)}, {ID: "bb", Name: "Bob", UUID: newUUID(), Token: randHex(16)}}
	s := &server{dir: dir, data: d}
	post := func(body string) error {
		r := httptest.NewRequest("POST", "/manage", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.PostForm, _ = url.ParseQuery(body)
		return manageUsers(&post{s: s, r: r})
	}
	if post("op=disable&id=aa&id=cc&sure=yes") == nil || post("op=disable&id=aa") == nil || s.data.Devices[0].Disabled {
		t.Fatal("invalid selection accepted")
	}
	if post("op=limits&id=aa&id=bb&dateChange=on&expires=2000-01-01&sure=yes") != nil || !s.data.Devices[1].Disabled {
		t.Fatal("expiry")
	}
	if post("op=edit&id=aa&group=dev&note=private") != nil || post("op=copy&id=aa&name=copy&sure=yes") != nil {
		t.Fatal("copy")
	}
	got, err := load(dir)
	if err != nil || len(got.Devices) != 3 {
		t.Fatal("persistence")
	}
	a, b := got.Devices[0], got.Devices[2]
	if b.Note != "" || a.Note != "private" || b.Group != "dev" || !b.Disabled || b.UUID == a.UUID || b.Token == a.Token || b.ID == a.ID {
		t.Fatal("identity or metadata")
	}
}

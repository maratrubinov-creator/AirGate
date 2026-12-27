package main

import (
	"os"
	"testing"
	"time"
)

func TestTaskNow(t *testing.T) {
	old := taskDir
	defer func() { taskDir = old }()
	taskDir = t.TempDir()
	s := &server{dir: t.TempDir()}
	// The report of an earlier task is already there.
	os.WriteFile(taskDir+"/result", []byte("ok maintain check\n"), 0o600)
	past := time.Now().Add(-time.Minute)
	os.Chtimes(taskDir+"/result", past, past)
	if s.maintain("restart", "") == nil || s.maintain("rm", "yes") == nil {
		t.Fatal("unconfirmed")
	}
	if err := s.maintain("check", ""); err != nil {
		t.Fatal(err)
	}
	if got := s.taskNow(time.Now()); !got.Maintaining() {
		t.Fatalf("old report taken as new: %+v", got)
	}
	if err := s.maintain("modules", "yes"); err == nil {
		t.Fatal("accepted a second task before pickup")
	}
	if err := os.Remove(s.dir + "/task"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(taskDir+"/result", []byte("ok maintain check\n"), 0o600)
	if got := s.taskNow(time.Now()); got.State != "ok" {
		t.Fatalf("%+v", got)
	}
	if err := s.maintain("modules", "yes"); err != nil {
		t.Fatal(err)
	}
	if got := s.taskNow(time.Now().Add(time.Minute)); got.State != "error" {
		t.Fatalf("silent helper: %+v", got)
	}
	if step := (task{Log: "== xray 1 -> 2\nnoise\n  профиль VLESS XHTTP: работает\n{json}"}).Step(); step != "профиль VLESS XHTTP: работает" {
		t.Fatal(step)
	}
}

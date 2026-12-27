package main

import (
	"bytes"
	"os"
	"testing"
)

func TestRecoveryAndPendingTask(t *testing.T) {
	dir := t.TempDir()
	d := NewData("example.org", "pw")
	if err := save(dir, d); err != nil {
		t.Fatal(err)
	}
	d.BackupOn = true
	if err := save(dir, d); err != nil {
		t.Fatal(err)
	}
	file := dir + "/data.json"
	for _, bad := range []string{"{}", "{", ""} {
		if bad == "" {
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(file, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if recovered, err := load(dir); err != nil || recovered.BackupOn || recovered.confirmRecovery != (bad != "{") {
			t.Fatal("missing previous revision", err)
		}
		if err := save(dir, d); err != nil {
			t.Fatal(err)
		}
	}
	old := taskDir
	taskDir = t.TempDir()
	defer func() { taskDir = old }()
	if request(dir, "maintain", "check") != nil || request(dir, "maintain", "panel") == nil {
		t.Fatal("pending request overwritten")
	}
	b, err := os.ReadFile(dir + "/task")
	if err != nil || string(b) != "maintain check\n" {
		t.Fatal("lost request")
	}
}

func TestStagedFailure(t *testing.T) {
	dir := t.TempDir()
	old, cert := taskDir, certDir
	taskDir, certDir = t.TempDir(), dir
	defer func() { taskDir, certDir = old, cert }()
	stub := dir + "/xray"
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XRAY_BIN", stub)
	s := &server{dir: dir, data: NewData("example.org", "pw")}
	if err := s.apply(func(*Data) {}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(dir + "/xray.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir+"/data.json.tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	change := func(d *Data) { d.Paused = true }
	if s.apply(change) == nil {
		t.Fatal("expected write error")
	}
	if err := os.Remove(dir + "/data.json.tmp"); err != nil {
		t.Fatal(err)
	}
	if request(dir, "net") != nil || s.applyWith(change, networkJob(true)) == nil {
		t.Fatal("expected busy helper")
	}
	after, err := os.ReadFile(dir + "/xray.json")
	d, readErr := load(dir)
	if err != nil || readErr != nil || d.Paused || s.data.Paused || !bytes.Equal(before, after) {
		t.Fatal("state diverged")
	}
}

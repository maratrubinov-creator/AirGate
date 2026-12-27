package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type mockBot int

func (m mockBot) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "api.telegram.org" || r.Method != "POST" || r.PostFormValue("chat_id") != "-101" || !strings.Contains(r.PostFormValue("text"), "AirGate") {
		return nil, io.ErrUnexpectedEOF
	}
	return &http.Response{StatusCode: int(m), Body: io.NopCloser(strings.NewReader(`{"ok":true}`))}, nil
}

func TestBotSettings(t *testing.T) {
	s := &server{dir: t.TempDir()}
	token := "123456:" + strings.Repeat("x", 30)
	r := httptest.NewRequest("POST", "/alerts", strings.NewReader("mode=save&token="+token+"&chat=-101&enabled=yes"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := setAlerts(&post{s: s, r: r}); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(s.dir + "/notify.json")
	c := readAlerts(s.dir)
	if err != nil || st.Mode().Perm() != 0o600 || !c.Enabled || deliver(c, "test", mockBot(200)) != nil {
		t.Fatal("delivery")
	}
	if err := deliver(c, "test", mockBot(401)); err == nil || strings.Contains(err.Error(), token) {
		t.Fatal("redaction")
	}
	if alertSummary([]diagnostic{{"Диск", "private", true}, {"ok", "secret", false}}) != "Диск" {
		t.Fatal("unexpected message")
	}
}

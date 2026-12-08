package main

import (
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestHealth(t *testing.T) {
	mtproto = true
	defer func() { mtproto = false }()
	code := http.StatusOK
	site := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
	defer site.Close()
	pool := x509.NewCertPool()
	pool.AddCert(site.Certificate())
	defer func(a, b string, r *x509.CertPool, d string) {
		frontAddr, certAddr, frontRoots, tlsFrontDir = a, b, r, d
	}(frontAddr, certAddr, frontRoots, tlsFrontDir)
	addr := site.Listener.Addr().String()
	frontAddr, certAddr, frontRoots, tlsFrontDir = addr, addr, pool, t.TempDir()
	healthRetry = 0
	d := &Data{Domain: "example.com"} // the test certificate is for this name
	s := &server{data: d}
	check := func(want string) {
		t.Helper()
		s.checkHealth()
		got := strings.Join(s.problems, "\n")
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Fatalf("want %q, got %q", want, got)
		}
	}
	check("")
	code = http.StatusBadGateway
	check("ошибкой 502")
	code = http.StatusOK
	d.Domain = "other.invalid"
	check("сертификат недействителен")
	d.Domain = "example.com"
	frontAddr = "127.0.0.1:1"
	check("через порт 443")
	frontAddr = addr
	d.TgTLS = "example.com"
	check("TLS-профиль")
	os.WriteFile(tlsFrontDir+"/example.com.json", nil, 0o644)
	check("")
}

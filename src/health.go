package main

// The sites are what a stranger sees, so a broken one is worth a warning. Each
// name is opened the way a visitor opens it: through port 443 of this server,
// with the certificate checked.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	healthEvery = 5 * time.Minute
	certSoon    = 7 // days; certbot renews about a month ahead
)

var (
	frontAddr  = "127.0.0.1:443" // Xray, or nginx when the Telegram proxies are on
	frontRoots *x509.CertPool    // nil: the system's
	// telemt keeps here the TLS profile it copied from the Fake TLS site.
	tlsFrontDir = "/var/lib/vpnpanel-telemt/tlsfront"
	healthRetry = 15 * time.Second
)

// openSite asks for the front page of a name at an address of this server.
func openSite(name, addr string) (status, days int, err error) {
	client := &http.Client{Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{ServerName: name, RootCAs: frontRoots},
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, addr)
			},
		}}
	r, err := client.Get("https://" + name + "/")
	if err != nil {
		return 0, 0, err
	}
	defer r.Body.Close()
	io.Copy(io.Discard, io.LimitReader(r.Body, 1<<20))
	return r.StatusCode, int(time.Until(r.TLS.PeerCertificates[0].NotAfter).Hours() / 24), nil
}

// siteProblem is empty when the site of the name is fine.
func siteProblem(name string) string {
	status, days, err := openSite(name, frontAddr)
	switch {
	case err != nil:
		if _, _, direct := openSite(name, certAddr); direct == nil {
			return name + ": веб-сервер отвечает, но через порт 443 сайт не открывается"
		}
		return name + ": сайт не открывается или сертификат недействителен"
	case status != http.StatusOK:
		return fmt.Sprintf("%s: сайт отвечает ошибкой %d", name, status)
	case days <= certSoon:
		return fmt.Sprintf("%s: сертификат истекает через %d дн. и не продлевается", name, days)
	}
	return ""
}

func health(d *Data) (out []string) {
	for _, name := range []string{d.Domain, d.TgWeb, d.TgTLS} {
		if name == "" {
			continue
		}
		if p := siteProblem(name); p != "" {
			out = append(out, p)
		}
	}
	// Without the profile telemt imitates a made-up one. A folder the panel may
	// not read says nothing, so only a missing file counts.
	if d.TgTLS != "" && d.On("tgtls") {
		if _, err := os.Stat(filepath.Join(tlsFrontDir, d.TgTLS+".json")); errors.Is(err, fs.ErrNotExist) {
			out = append(out, d.TgTLS+": прокси Telegram не снял TLS-профиль сайта")
		}
	}
	return out
}

// checkHealth looks twice before complaining: services restart now and then.
func (s *server) checkHealth() {
	s.mu.Lock()
	data := *s.data
	s.mu.Unlock()
	found := health(&data)
	if len(found) > 0 {
		time.Sleep(healthRetry)
		found = health(&data)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checked = time.Now()
	if (len(found) == 0) != (len(s.problems) == 0) {
		s.events.add("Проверка сайта и TLS", len(found) > 0)
	}
	s.problems = found
}

func (s *server) watchHealth() {
	time.Sleep(30 * time.Second)
	for {
		s.checkHealth()
		time.Sleep(healthEvery)
	}
}

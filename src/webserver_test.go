package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// nginxConf runs the generator of lib.sh with the files in a test folder.
func nginxConf(t *testing.T, dir, web, tg, site string) string {
	t.Helper()
	cmd := exec.Command("bash", "-c", `set -euo pipefail
. ../lib.sh
reserve_path() { echo abc123; }
SITE="$1/site" SITES="$1/sites" ACME="$1/acme" LE="$1/le"
nginx_conf main.test f00d "$2" "$3" "$4"`, "_", dir, web, tg, site)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return string(out)
}

func TestNginxConfigParts(t *testing.T) {
	dir := t.TempDir()
	alone := nginxConf(t, dir, "", "", "yes")
	both := nginxConf(t, dir, "web.test", "", "yes")
	tg := nginxConf(t, dir, "web.test", "", "")
	for _, c := range []struct {
		conf, text string
		want       bool
	}{
		{alone, "stream {", false}, {alone, "grpc_pass grpc://127.0.0.1:2098", true}, {alone, "listen 80 default_server", true},
		{both, "stream {", true}, {both, "server_name web.test;", true}, {both, "listen 127.0.0.1:8444", true},
		{tg, "stream {", true}, {tg, "listen 80", false}, {tg, "8444", false},
		{alone, "Strict-Transport-Security", true}, {tg, "Strict-Transport-Security", false},
	} {
		if strings.Contains(c.conf, c.text) != c.want {
			t.Error("wrong", c.text, c.want)
		}
	}
}

// The real nginx serves the generated settings: every masking site, the panel,
// the subscriptions and the XHTTP + TLS profile. The GitHub build has nginx, so
// there this must run; elsewhere it is skipped without one.
func TestNginxServes(t *testing.T) {
	bin, err := exec.LookPath("nginx")
	if err != nil {
		bin = "/usr/sbin/nginx"
		if _, err := os.Stat(bin); err != nil {
			if os.Getenv("GITHUB_ACTIONS") != "" {
				t.Fatal("nginx is missing on the build machine")
			}
			t.Skip("no nginx here")
		}
	}
	dir := t.TempDir()
	os.Chmod(dir, 0o755)
	put := func(name, text string) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("site/index.html", "main site")
	put("site/404.html", "nothing here")
	put("sites/web.test/index.html", "web proxy site")
	put("acme/.well-known/acme-challenge/tok", "proof")
	pool := x509.NewCertPool()
	for _, name := range []string{"main.test", "web.test", "tls.test"} {
		key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
			NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), BasicConstraintsValid: true, IsCA: true,
			KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign}
		der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		k, _ := x509.MarshalECPrivateKey(key)
		c := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
		put("le/"+name+"/fullchain.pem", c)
		put("le/"+name+"/privkey.pem", string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: k})))
		pool.AppendCertsFromPEM([]byte(c))
	}

	// Stand-ins for the panel and for Xray, which speaks HTTP/2 without TLS.
	backend := func(addr string, h2c bool) {
		l, err := net.Listen("tcp", addr)
		if err != nil {
			t.Skip("port is busy: ", addr)
		}
		p := new(http.Protocols)
		p.SetHTTP1(!h2c)
		p.SetUnencryptedHTTP2(h2c)
		s := &http.Server{Protocols: p, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			fmt.Fprintf(w, "%s %s %s %s %d %s", r.Proto, r.URL.Path, r.Header.Get("X-Reserve"), r.Header.Get("X-Forwarded-For"), len(b), r.Host)
		})}
		go s.Serve(l)
		t.Cleanup(func() { s.Close() })
	}
	backend("127.0.0.1:2096", false)
	backend("127.0.0.1:2098", true)

	// The stream part needs a module and root; the web servers are what is tested.
	conf := nginxConf(t, dir, "web.test", "tls.test", "yes")
	conf = regexp.MustCompile(`(?s)\nstream \{.*?\n\}\n`).ReplaceAllString(conf, "")
	conf = regexp.MustCompile(`(?s)\tupstream telemt_web.*?proxy_next_upstream off;\n\t\t\}\n\t\}\n`).ReplaceAllString(conf, "")
	conf = strings.NewReplacer("user www-data;", "", "include /etc/nginx/modules-enabled/*.conf;", "",
		"/run/nginx.pid", dir+"/pid", "/var/log/nginx/error.log crit", dir+"/error.log",
		"listen 127.0.0.1:8444", "listen 127.0.0.1:18444", "listen 80", "listen 127.0.0.1:18080",
		"http {", "http {\n\tclient_body_temp_path "+dir+"/t1;\n\tproxy_temp_path "+dir+"/t2;\n\tfastcgi_temp_path "+dir+"/t3;\n\tuwsgi_temp_path "+dir+"/t4;\n\tscgi_temp_path "+dir+"/t5;").Replace(conf)
	conf = regexp.MustCompile(`(?m)^\t*listen \[::\].*\n`).ReplaceAllString(conf, "")
	put("nginx.conf", conf)
	cmd := exec.Command(bin, "-p", dir, "-e", dir+"/error.log", "-c", dir+"/nginx.conf", "-g", "daemon off;")
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Signal(os.Interrupt); cmd.Wait() })
	for i := 0; ; i++ {
		if c, err := net.Dial("tcp", "127.0.0.1:18444"); err == nil {
			c.Close()
			break
		}
		if i == 50 {
			t.Fatal("nginx did not start")
		}
		time.Sleep(100 * time.Millisecond)
	}

	get := func(method, address, body string, header ...string) (int, string, http.Header) {
		t.Helper()
		tr := &http.Transport{ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{RootCAs: pool}, DisableCompression: true}
		defer tr.CloseIdleConnections()
		tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			port := "18444"
			if strings.HasSuffix(addr, ":80") {
				port = "18080"
			}
			return (&net.Dialer{}).DialContext(ctx, network, "127.0.0.1:"+port)
		}
		hc := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		r, _ := http.NewRequest(method, address, strings.NewReader(body))
		for i := 0; i+1 < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		res, err := hc.Do(r)
		if err != nil {
			return 0, err.Error(), nil
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b), res.Header
	}
	check := func(method, address string, code int, want string, header ...string) {
		t.Helper()
		got, body, _ := get(method, address, "", header...)
		if got != code || !strings.Contains(body, want) {
			t.Errorf("%s %s: %d %q, want %d %q", method, address, got, body, code, want)
		}
	}
	check("GET", "https://main.test/", 200, "main site")
	check("GET", "https://web.test/", 200, "web proxy site")
	check("GET", "https://tls.test/", 200, "main site") // no site of its own
	check("GET", "https://main.test/nope", 404, "nothing here")
	check("GET", "https://web.test/nope", 404, "")
	check("GET", "https://main.test/", 404, "", "Service-Worker", "script")
	check("GET", "https://main.test/f00d/users", 200, "HTTP/1.1 /f00d/users")
	check("GET", "https://main.test/s/token", 200, "/s/token")
	check("GET", "http://main.test/x", 308, "")
	check("GET", "http://main.test/.well-known/acme-challenge/tok", 200, "proof")
	check("GET", "http://new.test/.well-known/acme-challenge/tok", 200, "proof")
	code, body, _ := get("POST", "https://main.test/abc123/tail/x", strings.Repeat("a", 3<<20))
	if code != 200 || body != "HTTP/2.0 /abc123/tail/x 1 192.0.2.1 3145728 main.test" {
		t.Errorf("XHTTP + TLS: %d %q", code, body)
	}
	if code, _, _ := get("GET", "https://other.test/", ""); code != 0 {
		t.Error("an unknown name must get no certificate")
	}
}

// Caddy lets certbot prove every name through it, the proxy ones too.
func TestCaddyPassesChallenges(t *testing.T) {
	out, err := exec.Command("bash", "-c", `set -euo pipefail
. ../lib.sh
reserve_path() { :; }
runuser() { :; }
caddy() { :; }
f="$1/Caddyfile"
eval "$(declare -f write_caddyfile | sed "s#/etc/caddy/Caddyfile#$f#g")"
SITE=/s SITES=/ss ACME=/a
write_caddyfile main.test f00d web.test tls.test
cat "$f"`, "_", t.TempDir()).CombinedOutput()
	if err != nil || strings.Count(string(out), "handle /.well-known/acme-challenge/*") != 3 ||
		strings.Count(string(out), "Strict-Transport-Security") != 1 {
		t.Fatalf("%v: %s", err, out)
	}
}

// The helper runs with umask 027, and the panel, not being root, reads the mark.
func TestWebMarkIsReadable(t *testing.T) {
	mark := t.TempDir() + "/web"
	out, err := exec.Command("bash", "-c", `set -euo pipefail
. ../lib.sh
umask 027
WEB_MARK="$1"
mark_nginx`, "_", mark).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if st, err := os.Stat(mark); err != nil || st.Mode().Perm() != 0o644 {
		t.Fatal("the panel cannot read the mark", err)
	}
}

func TestSwitchWebServer(t *testing.T) {
	dir := t.TempDir()
	taskDir, webMark = t.TempDir(), dir+"/web"
	defer func() { webMark = "/etc/vpnpanel.web" }()
	s := &server{dir: dir, data: NewData("example.org", "pw"), mon: newMonitor()}
	press := func(form string) string {
		p := testPost(s, form)
		if err := switchWebServer(p); err != nil {
			return err.Error()
		}
		b, _ := os.ReadFile(dir + "/task")
		os.Remove(dir + "/task")
		return string(b)
	}
	if press("to=nginx") != "" || press("to=apache&sure=yes") == "" || press("to=caddy&sure=yes") != "" {
		t.Error("nothing must be asked of the helper")
	}
	if got := press("to=nginx&sure=yes"); got != "webserver nginx\n" {
		t.Errorf("%q", got)
	}
	os.WriteFile(webMark, []byte("nginx\n"), 0o600)
	if webServer() != "nginx" {
		t.Error("the mark is not read")
	}
}

func testPost(s *server, form string) *post {
	r := httptest.NewRequest("POST", "/", strings.NewReader(form))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return &post{s: s, r: r}
}

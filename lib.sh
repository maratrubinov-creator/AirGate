# Общие функции install.sh и update.sh.
SITE=/var/www/vpnpanel-site
SITE_SUM=/etc/vpnpanel.site.sha256

# Ставит сайт из репозитория. Если вы меняли файлы сайта, он не трогается.
install_site() {
  if [ -f "$SITE/index.html" ] && ! grep -q "A small personal page" "$SITE/index.html"; then
    if [ ! -f "$SITE_SUM" ] || ! (cd "$SITE" && sha256sum --quiet -c "$SITE_SUM" >/dev/null 2>&1); then
      echo "Сайт изменён вами, оставляю как есть."
      return 0
    fi
  fi
  rm -rf "$SITE"
  install -d -m 0755 "$SITE"
  cp -r "$1/site/." "$SITE/"
  chmod -R u=rwX,go=rX "$SITE"
  (cd "$SITE" && find . -type f -print0 | sort -z | xargs -0 sha256sum) >"$SITE_SUM"
}

write_caddyfile() { # домен секретный-путь [web-proxy-домен fake-tls-домен]
  cat >/etc/caddy/Caddyfile <<CADDY
{
	admin off
	auto_https disable_redirects
	servers {
		protocols h1 h2
	}
}

http://$1 {
	redir https://$1{uri} 308
}

https://$1:8444 {
	bind 127.0.0.1
	tls {
		issuer acme {
			disable_tlsalpn_challenge
		}
	}
	encode gzip
	handle /$2/* {
		reverse_proxy 127.0.0.1:2096
	}
	handle /s/* {
		reverse_proxy 127.0.0.1:2096
	}
	handle {
		root * $SITE
		file_server
	}
	handle_errors {
		root * $SITE
		rewrite * /404.html
		file_server
	}
}
CADDY
  if [ -n "${3:-}" ]; then
    cat >>/etc/caddy/Caddyfile <<CADDY

# Telegram web proxy: HTTPS кончается здесь, дальше запросы идут в telemt.
http://$3 {
	redir https://$3{uri} 308
}

https://$3:8444 {
	bind 127.0.0.1
	tls {
		issuer acme {
			disable_tlsalpn_challenge
		}
	}
	reverse_proxy 127.0.0.1:18080 {
		header_up X-Forwarded-For {remote_host}
		flush_interval -1
		stream_close_delay 5m
	}
}

# Fake TLS: telemt показывает посторонним этот сайт.
http://$4 {
	redir https://$4{uri} 308
}

https://$4:8444 {
	bind 127.0.0.1
	tls {
		issuer acme {
			disable_tlsalpn_challenge
		}
	}
	root * $SITE
	file_server
}
CADDY
  fi
  caddy validate --adapter caddyfile --config /etc/caddy/Caddyfile >/dev/null
}

# Hysteria 2: официальный сервер, копия сертификата Caddy, службы, буферы UDP.
HY2_VERSION=v2.14.0

install_hysteria_binary() { # папка репозитория
  if [ -x /usr/local/bin/hysteria ] && /usr/local/bin/hysteria version 2>/dev/null | grep -q "$HY2_VERSION"; then return 0; fi
  if [ -f "$1/hysteria-linux-amd64" ]; then
    echo "Ставлю Hysteria из файла рядом со скриптом"
    install -m 0755 "$1/hysteria-linux-amd64" /usr/local/bin/hysteria
    return 0
  fi
  local tmp url want
  tmp="$(mktemp -d)"
  url="https://github.com/apernet/hysteria/releases/download/app%2F$HY2_VERSION"
  for f in hysteria-linux-amd64 hashes.txt; do
    curl -fsSL --retry 8 --retry-delay 3 --retry-all-errors --connect-timeout 15 -o "$tmp/$f" "$url/$f"
  done
  want="$(awk '$2 ~ /(^|\/)hysteria-linux-amd64$/ {print $1}' "$tmp/hashes.txt")"
  [ -n "$want" ]
  echo "$want  $tmp/hysteria-linux-amd64" | sha256sum --quiet -c -
  install -m 0755 "$tmp/hysteria-linux-amd64" /usr/local/bin/hysteria
  rm -rf "$tmp"
}

setup_hysteria() { # домен папка-репозитория
  install_hysteria_binary "$2"

  cat >/etc/systemd/system/vpnpanel-hy2.service <<'UNIT'
[Unit]
Description=Hysteria 2 for VPN panel
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=0

[Service]
User=vpnpanel-xray
SupplementaryGroups=vpnpanel
Environment=HYSTERIA_DISABLE_UPDATE_CHECK=1
ExecStart=/usr/local/bin/hysteria server -c /var/lib/vpnpanel/hy2.yaml
Restart=on-failure
RestartSec=2
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
UNIT

  cat >/usr/local/sbin/vpnpanel-hy2-reload <<'SH'
#!/bin/sh
# Повторяет перезапуск, если настройки снова изменились во время него.
f=/var/lib/vpnpanel/hy2.yaml
while :; do
  a=$(sha256sum "$f")
  systemctl restart vpnpanel-hy2 || exit 1
  [ "$a" = "$(sha256sum "$f")" ] && break
done
SH
  cat >/etc/systemd/system/vpnpanel-hy2-reload.service <<'UNIT'
[Unit]
Description=Restart Hysteria after config change
StartLimitIntervalSec=0

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/vpnpanel-hy2-reload
UNIT
  cat >/etc/systemd/system/vpnpanel-hy2-reload.path <<'UNIT'
[Unit]
Description=Watch Hysteria config

[Path]
PathChanged=/var/lib/vpnpanel/hy2.yaml

[Install]
WantedBy=multi-user.target
UNIT

  cat >/usr/local/sbin/vpnpanel-cert <<'SH'
#!/bin/sh
# Копирует свежий сертификат Caddy и перезапускает Hysteria, только если он изменился.
set -eu
domain="$1"
out=/var/lib/vpnpanel-cert
crt=$(find /var/lib/caddy/.local/share/caddy/certificates -name "$domain.crt" -printf '%T@ %p\n' | sort -rn | head -1 | cut -d' ' -f2-)
[ -n "$crt" ] || { echo "сертификат для $domain не найден" >&2; exit 1; }
install -d -m 0750 -o root -g vpnpanel "$out"
if cmp -s "$crt" "$out/cert.pem"; then exit 0; fi
install -m 0640 -o root -g vpnpanel "${crt%.crt}.key" "$out/key.pem"
install -m 0640 -o root -g vpnpanel "$crt" "$out/cert.pem"
systemctl try-restart vpnpanel-hy2
SH
  chmod 0755 /usr/local/sbin/vpnpanel-cert /usr/local/sbin/vpnpanel-hy2-reload
  cat >/etc/systemd/system/vpnpanel-cert.service <<UNIT
[Unit]
Description=Copy TLS certificate for Hysteria 2

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/vpnpanel-cert $1
UNIT
  cat >/etc/systemd/system/vpnpanel-cert.timer <<'UNIT'
[Unit]
Description=Daily certificate check

[Timer]
OnCalendar=daily
RandomizedDelaySec=3h
Persistent=true

[Install]
WantedBy=timers.target
UNIT
  printf 'net.core.rmem_max=16777216\nnet.core.wmem_max=16777216\n' >/etc/sysctl.d/90-vpnpanel.conf
  sysctl -q -p /etc/sysctl.d/90-vpnpanel.conf || echo "Буферы UDP изменить не удалось, продолжаю."
  systemctl daemon-reload
  /usr/local/sbin/vpnpanel-cert "$1"
  systemctl enable --now vpnpanel-cert.timer >/dev/null 2>&1
  if command -v ufw >/dev/null && ufw status | grep -q "^Status: active"; then
    ufw allow 443/udp >/dev/null
  fi
}

# Вызывать после "vpnpanel render", когда hy2.yaml уже создан.
start_hysteria() {
  systemctl enable vpnpanel-hy2 vpnpanel-hy2-reload.path >/dev/null 2>&1
  systemctl restart vpnpanel-hy2-reload.path vpnpanel-hy2
}

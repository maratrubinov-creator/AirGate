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
  if id vpnpanel >/dev/null 2>&1; then chown -R vpnpanel:vpnpanel "$SITE"; fi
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
	# Сайт нельзя превратить в service worker, который перехватил бы запросы панели.
	@worker header Service-Worker *
	handle @worker {
		respond 404
	}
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
  # Дополнительные имена прокси Telegram. Caddy получает для них сертификаты;
  # снаружи на 443 их принимают nginx и telemt (см. telegram.sh).
  local d
  for d in "${3:-}" "${4:-}"; do
    [ -n "$d" ] || continue
    cat >>/etc/caddy/Caddyfile <<CADDY

http://$d {
	redir https://$d{uri} 308
}

https://$d:8444 {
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
  done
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
# Первая строка "# off" означает, что Hysteria выключена в панели.
ExecCondition=/bin/sh -c '! grep -qx "# off" /var/lib/vpnpanel/hy2.yaml'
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

# Помощник с правами root. Панель кладёт одну строку в файл task, а помощник
# принимает только перечисленные ниже команды и сам проверяет их.
LIBDIR=/usr/local/lib/vpnpanel

setup_helper() { # папка репозитория
  if ! command -v nft >/dev/null; then DEBIAN_FRONTEND=noninteractive apt-get install -y -qq nftables >/dev/null; fi
  if [ "$(cd "$1" && pwd)" != "$LIBDIR" ]; then
    rm -rf "$LIBDIR"
    install -d -m 0755 "$LIBDIR"
    install -m 0755 "$1/vpnpanel" "$1/telegram.sh" "$LIBDIR/"
    install -m 0644 "$1/lib.sh" "$LIBDIR/"
    cp -r "$1/site" "$LIBDIR/site"
    chmod -R u=rwX,go=rX "$LIBDIR/site"
  fi
  install -d -m 0750 -o root -g vpnpanel /var/lib/vpnpanel-task

  cat >/usr/local/sbin/vpnpanel-task <<'SH'
#!/bin/bash
set -u
req=/var/lib/vpnpanel/task
out=/var/lib/vpnpanel-task
[ -e "$req" ] || [ -L "$req" ] || exit 0
# Читаем от имени панели: подменённая ссылка не откроет чужие файлы.
line="$(runuser -u vpnpanel -- head -c 200 "$req" 2>/dev/null | head -n 1)"
rm -f "$req"
read -r cmd a b c extra <<<"$line"
name='^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$'
run=()
case "$cmd" in
  net) [ -z "$a" ] && run=(/usr/local/sbin/vpnpanel-net) ;;
  web) [ -z "$a" ] && run=(systemctl restart caddy) ;;
  telegram)
    if [ "$a" = off ] && [ -z "$b" ]; then
      run=(bash /usr/local/lib/vpnpanel/telegram.sh off)
    elif [ "$a" = on ] && [[ "$b" =~ $name ]] && [[ "$c" =~ $name ]] && [ -z "$extra" ]; then
      run=(bash /usr/local/lib/vpnpanel/telegram.sh "$b" "$c")
    fi ;;
esac
umask 027
status() { echo "$1 $cmd" >"$out/result"; chgrp vpnpanel "$out/result"; }
[ "${#run[@]}" -gt 0 ] || { echo "неизвестная заявка отклонена" >&2; exit 0; }
: >"$out/log"; chgrp vpnpanel "$out/log"
status running
sleep 2 # панель успевает ответить браузеру
if "${run[@]}" 2>&1 | sed -uE 's/[0-9a-f]{32,}/<скрыто>/g' >>"$out/log"; [ "${PIPESTATUS[0]}" = 0 ]; then
  status ok
else
  status error
fi
SH

  cat >/usr/local/sbin/vpnpanel-net <<'SH'
#!/bin/bash
# Открывает порт Hysteria и перенаправляет на него диапазон для смены портов.
set -euo pipefail
read -r hy from to <<<"$(runuser -u vpnpanel -- /usr/local/bin/vpnpanel ports)"
[[ "$hy $from $to" =~ ^[0-9]+\ [0-9]+\ [0-9]+$ ]]
rule=""
if [ "$from" -gt 0 ]; then rule="udp dport $from-$to redirect to :$hy"; fi
nft -f - <<NFT
table inet vpnpanel
delete table inet vpnpanel
table inet vpnpanel {
	chain pre {
		type nat hook prerouting priority dstnat; policy accept;
		$rule
	}
}
NFT
if command -v ufw >/dev/null && ufw status | grep -q "^Status: active"; then
  ufw allow "$hy/udp" >/dev/null
fi
echo "порт Hysteria $hy${rule:+, смена портов $from-$to}"
SH
  chmod 0755 /usr/local/sbin/vpnpanel-task /usr/local/sbin/vpnpanel-net

  cat >/etc/systemd/system/vpnpanel-task.service <<'UNIT'
[Unit]
Description=Root helper for VPN panel requests
StartLimitIntervalSec=0

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/vpnpanel-task
TimeoutStartSec=15min
UNIT
  cat >/etc/systemd/system/vpnpanel-task.path <<'UNIT'
[Unit]
Description=Watch VPN panel requests

[Path]
PathExists=/var/lib/vpnpanel/task

[Install]
WantedBy=multi-user.target
UNIT
  cat >/etc/systemd/system/vpnpanel-net.service <<'UNIT'
[Unit]
Description=UDP ports for VPN panel
After=network-online.target ufw.service
Wants=network-online.target

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/vpnpanel-net

[Install]
WantedBy=multi-user.target
UNIT
  rm -f /var/lib/vpnpanel-task/result
  # Панель меняет сайт сама.
  chown -R vpnpanel:vpnpanel "$SITE"
  install -d -m 0755 /etc/systemd/system/vpnpanel.service.d
  printf '[Service]\nReadWritePaths=%s\n' "$SITE" >/etc/systemd/system/vpnpanel.service.d/site.conf
  systemctl daemon-reload
  systemctl restart vpnpanel
  systemctl enable --now vpnpanel-task.path >/dev/null 2>&1
  systemctl enable vpnpanel-net >/dev/null 2>&1
  systemctl restart vpnpanel-net
}

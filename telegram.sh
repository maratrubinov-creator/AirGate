#!/usr/bin/env bash
# Включает или выключает прокси для Telegram (telemt): web proxy.
#   bash telegram.sh web.example.com
# Второе имя (MTProto Fake TLS) пока не нужно: этот прокси отложен.
#   bash telegram.sh web.example.com tls.example.com
#   bash telegram.sh off
# Пока прокси включены, порт 443 принимает nginx и разводит соединения по именам.
# При ошибке всё возвращается как было.
set -Eeuo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
DATA=/var/lib/vpnpanel
ASSET=/usr/local/share/xray
MARKER=/etc/vpnpanel.telegram
TELEMT_VERSION=3.5.16
. "$HERE/lib.sh"

die() { echo "$(t ОШИБКА ERROR): $*" >&2; exit 1; }
step() { echo; echo "== $*"; }
panel() { runuser -u vpnpanel -- env XRAY_LOCATION_ASSET="$ASSET" UI_LANG="${UI_LANG:-ru}" /usr/local/bin/vpnpanel "$@"; }

[ "$(id -u)" = 0 ] || die "$(t "запустите от root или через sudo" "run as root or with sudo")"
[ -e /etc/vpnpanel.installed ] && [ -f "$DATA/data.json" ] || die "$(t "панель не установлена, используйте install.sh" "the panel is not installed, use install.sh")"
panel telegram >/dev/null 2>&1 || die "$(t "панель старой версии, сначала запустите update.sh" "the panel is outdated, run update.sh first")"

INFO="$(panel info)"
DOMAIN="$(sed -E 's#.*https://([^/]+)/.*#\1#' <<<"$INFO")"
PANEL_PATH="$(sed -E 's#.*https://[^/]+/([0-9a-f]+)/.*#\1#' <<<"$INFO")"
read -r OLD_WEB OLD_TLS OLD_IP <<<"$(panel telegram)" || true
[ "$OLD_TLS" != - ] || OLD_TLS=""

# Отвечает ли имя через общий порт 443 с действующим сертификатом и страницей 200.
page() { curl -fsS -m 10 -o /dev/null --resolve "$1:443:127.0.0.1" "https://$1/"; }

if [ "${1:-}" = off ] && [ $# = 1 ]; then
  [ -n "$OLD_WEB" ] || die "$(t "прокси Telegram и так выключены" "the Telegram proxies are already off")"
  step "$(t "Выключаю прокси Telegram" "Turning the Telegram proxies off")"
  systemctl stop vpnpanel
  systemctl disable --now nginx vpnpanel-tg-cert.timer vpnpanel-telemt-reload.path vpnpanel-telemt >/dev/null 2>&1 || true
  panel telegram off
  systemctl restart vpnpanel-xray
  write_caddyfile "$DOMAIN" "$PANEL_PATH"
  systemctl restart caddy vpnpanel
  rm -f "$DATA/telemt.toml"
  sleep 3
  panel selftest
  echo; echo "$(t "ГОТОВО. Прокси Telegram выключены, порт 443 снова у Xray." "DONE. The Telegram proxies are off, port 443 is back with Xray.")"
  exit 0
fi

[ $# = 1 ] || [ $# = 2 ] || die "$(t "использование: bash telegram.sh web.домен  |  bash telegram.sh off" "usage: bash telegram.sh web.domain  |  bash telegram.sh off")"
WEB="$1" TLS="${2:-}"
cmp -s "$HERE/vpnpanel" /usr/local/bin/vpnpanel || die "$(t "панель старой версии, сначала запустите update.sh" "the panel is outdated, run update.sh first")"
[ -z "$OLD_WEB" ] || die "$(t "прокси уже включён ($OLD_WEB); сначала bash telegram.sh off" "the proxy is already on ($OLD_WEB); run bash telegram.sh off first")"
for d in "$WEB" ${TLS:+"$TLS"}; do
  [[ "$d" =~ ^[a-z0-9.-]+\.[a-z0-9-]+$ ]] || die "$(t "имя $d: нужны строчные латинские буквы" "name $d: lowercase Latin letters are required")"
done
[ "$WEB" != "$TLS" ] && [ "$WEB" != "$DOMAIN" ] && [ "$TLS" != "$DOMAIN" ] || die "$(t "имена должны быть разными" "the names must be different")"
IP="$(getent ahostsv4 "$DOMAIN" | awk '{print $1; exit}')" || true
[ -n "$IP" ] || die "$(t "не удалось узнать адрес $DOMAIN" "could not resolve $DOMAIN")"
for d in "$WEB" ${TLS:+"$TLS"}; do
  got="$(getent ahostsv4 "$d" | awk '{print $1; exit}')" || true
  [ "$got" = "$IP" ] || die "$(t "$d должен указывать на $IP, а указывает на '${got:-никуда}' (проверьте A-запись, без проксирования Cloudflare)" "$d must point to $IP but points to '${got:-nowhere}' (check the A record, no Cloudflare proxying)")"
done
if [ ! -e "$MARKER" ] && command -v nginx >/dev/null; then die "$(t "nginx уже установлен не этим скриптом" "nginx was installed by something else")"; fi
for p in 7444 8445 8446 18080; do
  [ -z "$(ss -Htln "sport = :$p")" ] || die "$(t "порт $p занят (ss -tlnp)" "port $p is busy (ss -tlnp)")"
done

step "telemt $TELEMT_VERSION"
HAVE="$(/usr/local/bin/telemt --version 2>/dev/null | grep -oE '[0-9]+(\.[0-9]+)+' | awk 'NR==1')" || true
if ! { [ -n "$HAVE" ] && at_least "$HAVE" "$TELEMT_VERSION"; }; then
  TMP="$(mktemp -d)"
  F=telemt-x86_64-linux-gnu.tar.gz
  if [ -f "$HERE/$F" ] && [ -f "$HERE/$F.sha256" ]; then
    cp "$HERE/$F" "$HERE/$F.sha256" "$TMP/"
  else
    url="https://github.com/telemt/telemt/releases/download/$TELEMT_VERSION"
    fetch_show "$url/$F" "$TMP/$F" telemt
    curl -fsSL --retry 8 --retry-delay 3 --retry-all-errors --connect-timeout 15 -o "$TMP/$F.sha256" "$url/$F.sha256"
  fi
  echo "$(awk '{print $1; exit}' "$TMP/$F.sha256")  $TMP/$F" | sha256sum --quiet -c -
  tar -xzf "$TMP/$F" -C "$TMP"
  install -m 0755 "$TMP/telemt" /usr/local/bin/telemt
  rm -rf "$TMP"
fi

step "nginx"
if ! command -v nginx >/dev/null; then
  touch "$MARKER"
  # Не даём пакету запуститься: порт 80 занят Caddy.
  systemctl mask nginx >/dev/null 2>&1
  apt-get update -q
  DEBIAN_FRONTEND=noninteractive apt-get -o Dpkg::Use-Pty=0 install -y -q nginx libnginx-mod-stream
  systemctl unmask nginx >/dev/null 2>&1
  systemctl disable --now nginx >/dev/null 2>&1 || true
fi
touch "$MARKER"

id vpnpanel-telemt >/dev/null 2>&1 || useradd --system --user-group --no-create-home --shell /usr/sbin/nologin vpnpanel-telemt
cat >/etc/systemd/system/vpnpanel-telemt.service <<'UNIT'
[Unit]
Description=Telegram proxy (telemt) for VPN panel
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=0

[Service]
User=vpnpanel-telemt
SupplementaryGroups=vpnpanel
StateDirectory=vpnpanel-telemt
WorkingDirectory=/var/lib/vpnpanel-telemt
ExecStart=/usr/local/bin/telemt /var/lib/vpnpanel/telemt.toml
Restart=on-failure
RestartSec=2
NoNewPrivileges=true
CapabilityBoundingSet=
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
UNIT
cat >/usr/local/sbin/vpnpanel-telemt-reload <<'SH'
#!/bin/sh
# Повторяет перезапуск, если настройки снова изменились во время него.
f=/var/lib/vpnpanel/telemt.toml
while :; do
  a=$(sha256sum "$f")
  systemctl restart vpnpanel-telemt || exit 1
  [ "$a" = "$(sha256sum "$f")" ] && break
done
SH
chmod 0755 /usr/local/sbin/vpnpanel-telemt-reload
cat >/etc/systemd/system/vpnpanel-telemt-reload.service <<'UNIT'
[Unit]
Description=Restart telemt after config change
StartLimitIntervalSec=0

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/vpnpanel-telemt-reload
UNIT
cat >/etc/systemd/system/vpnpanel-telemt-reload.path <<'UNIT'
[Unit]
Description=Watch telemt config

[Path]
PathChanged=/var/lib/vpnpanel/telemt.toml

[Install]
WantedBy=multi-user.target
UNIT
cat >/usr/local/sbin/vpnpanel-tg-cert <<'SH'
#!/bin/sh
# Копирует сертификат web proxy из Caddy для nginx и перечитывает nginx, если он изменился.
set -eu
domain="$1"
out=/etc/vpnpanel-tg
crt=$(find /var/lib/caddy/.local/share/caddy/certificates -name "$domain.crt" -printf '%T@ %p\n' | sort -rn | head -1 | cut -d' ' -f2-)
[ -n "$crt" ] || { echo "сертификат для $domain не найден" >&2; exit 1; }
install -d -m 0700 "$out"
if cmp -s "$crt" "$out/cert.pem"; then exit 0; fi
install -m 0600 "${crt%.crt}.key" "$out/key.pem"
install -m 0600 "$crt" "$out/cert.pem"
if systemctl is-active --quiet nginx; then systemctl reload nginx; fi
SH
chmod 0755 /usr/local/sbin/vpnpanel-tg-cert
cat >/etc/systemd/system/vpnpanel-tg-cert.service <<UNIT
[Unit]
Description=Copy TLS certificate for the Telegram web proxy

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/vpnpanel-tg-cert $WEB
UNIT
cat >/etc/systemd/system/vpnpanel-tg-cert.timer <<'UNIT'
[Unit]
Description=Daily certificate check for the Telegram web proxy

[Timer]
OnCalendar=daily
RandomizedDelaySec=3h
Persistent=true

[Install]
WantedBy=timers.target
UNIT
systemctl daemon-reload

BACKUP="/root/vpnpanel-backup-$(date +%Y%m%d-%H%M%S)"
(umask 077 && mkdir "$BACKUP")
cp -a "$DATA/data.json" "$DATA/xray.json" /etc/caddy/Caddyfile "$BACKUP/"

rollback() {
  trap - ERR
  set +e
  echo; echo "$(t "Не получилось. Журнал telemt:" "It failed. telemt log:")"
  journalctl -u vpnpanel-telemt -n 25 --no-pager | sed -E 's/[0-9a-f]{32,}/<скрыто>/g'
  echo "$(t "Возвращаю как было..." "Restoring the previous state...")"
  systemctl stop vpnpanel
  systemctl disable --now nginx vpnpanel-tg-cert.timer vpnpanel-telemt-reload.path vpnpanel-telemt >/dev/null 2>&1
  restore_data "$BACKUP" "$DATA"
  rm -f "$DATA/telemt.toml"
  cp -a "$BACKUP/Caddyfile" /etc/caddy/Caddyfile
  systemctl restart caddy vpnpanel-xray vpnpanel
  echo "$(t "Возвращено. VPN работает по-прежнему. Пришлите вывод выше." "Restored. The VPN works as before. Send the output above.")"
  exit 1
}
trap rollback ERR

step "$(t "Сертификаты для $WEB $TLS (до 2 минут)" "Certificates for $WEB $TLS (up to 2 minutes)")"
write_caddyfile "$DOMAIN" "$PANEL_PATH" "$WEB" "$TLS"
systemctl restart caddy
for d in "$WEB" ${TLS:+"$TLS"}; do
  ok=
  for _ in $(seq 60); do
    # Здесь важен только сертификат: telemt ещё не запущен.
    if curl -sS -m 5 -o /dev/null --resolve "$d:8444:127.0.0.1" "https://$d:8444/" 2>/dev/null; then ok=1; break; fi
    sleep 2
  done
  [ -n "$ok" ] || { echo "$(t "Нет сертификата для $d. Проверьте A-запись и порт 80." "No certificate for $d. Check the A record and port 80.")"; false; }
done

/usr/local/sbin/vpnpanel-tg-cert "$WEB"

cat >"$BACKUP/nginx.conf" <<NGINX
# Создано telegram.sh. Порт 443 разводится по имени сервера (SNI).
# Настоящий адрес клиента передаётся дальше заголовком PROXY protocol.
user www-data;
worker_processes auto;
worker_rlimit_nofile 65536;
pid /run/nginx.pid;
error_log /var/log/nginx/error.log warn;
include /etc/nginx/modules-enabled/*.conf;

events {
	worker_connections 16384;
}

stream {
	# Без адресов клиентов: только имя, куда ушло, объём и длительность.
	log_format sni '\$time_iso8601 \$ssl_preread_server_name \$upstream_addr in=\$bytes_received out=\$bytes_sent t=\$session_time st=\$status';
	map \$ssl_preread_server_name \$backend {
		$WEB 127.0.0.1:7444;
${TLS:+		$TLS 127.0.0.1:8445;}
		default 127.0.0.1:8446;
	}
	server {
		listen 443;
$(grep -q . /proc/net/if_inet6 2>/dev/null && echo "		listen [::]:443;")
		ssl_preread on;
		proxy_protocol on;
		proxy_pass \$backend;
		proxy_connect_timeout 10s;
		proxy_timeout 1h;
		access_log /var/log/nginx/stream.log sni;
	}
}

# Telegram web proxy: HTTPS кончается здесь, дальше запросы идут в telemt.
http {
	server_tokens off;
	upstream telemt_web {
		server 127.0.0.1:18080;
		keepalive 32;
	}
	server {
		listen 127.0.0.1:7444 ssl http2 proxy_protocol;
		server_name $WEB;
		set_real_ip_from 127.0.0.1;
		real_ip_header proxy_protocol;
		access_log off;
		ssl_certificate /etc/vpnpanel-tg/cert.pem;
		ssl_certificate_key /etc/vpnpanel-tg/key.pem;
		ssl_protocols TLSv1.2 TLSv1.3;
		client_max_body_size 2m;
		location / {
			proxy_pass http://telemt_web;
			proxy_http_version 1.1;
			proxy_set_header Host \$host;
			proxy_set_header X-Forwarded-For \$remote_addr;
			proxy_set_header Connection "";
			proxy_read_timeout 90s;
			proxy_send_timeout 90s;
			proxy_request_buffering off;
			proxy_buffering off;
			proxy_next_upstream off;
		}
	}
}
NGINX
nginx -t -q -c "$BACKUP/nginx.conf"
cp "$BACKUP/nginx.conf" /etc/nginx/nginx.conf

step "$(t "Переключаю порт 443 (VPN прервётся на несколько секунд)" "Switching port 443 (the VPN drops for a few seconds)")"
systemctl stop vpnpanel
panel telegram "$WEB" "${TLS:--}" "$IP"
systemctl restart vpnpanel-xray
systemctl enable vpnpanel-telemt vpnpanel-telemt-reload.path nginx >/dev/null 2>&1
systemctl restart vpnpanel-telemt vpnpanel-telemt-reload.path nginx
systemctl enable --now vpnpanel-tg-cert.timer >/dev/null 2>&1
systemctl start vpnpanel

step "$(t "Проверка" "Checking")"
# telemt открывает порты не сразу, поэтому каждый порт ждём до минуты.
# Если служба за это время остановилась, дальше не ждём.
wait_port() { # порт
  local svc
  for _ in $(seq 30); do
    [ -z "$(ss -Htln "sport = :$1")" ] || return 0
    for svc in vpnpanel-telemt nginx; do
      if systemctl is-failed --quiet "$svc"; then
        echo "$(t "служба $svc остановилась:" "service $svc stopped:")"
        journalctl -u "$svc" -n 20 --no-pager | sed -E 's/[0-9a-f]{32,}/<скрыто>/g'
        return 1
      fi
    done
    sleep 2
  done
  echo "$(t "никто не слушает порт $1 (ждали 60 секунд)" "nothing listens on port $1 (waited 60 seconds)")"
  return 1
}
for p in 443 7444 8445 8446 18080; do wait_port "$p"; done
systemctl is-active --quiet vpnpanel-telemt
systemctl is-active --quiet nginx
for _ in $(seq 15); do page "$WEB" 2>/dev/null && break; sleep 2; done
page "$WEB"; echo "$(t "  $WEB: сайт отвечает (nginx -> telemt)" "  $WEB: the site answers (nginx -> telemt)")"
if [ -n "$TLS" ]; then
  for _ in $(seq 15); do page "$TLS" 2>/dev/null && break; sleep 2; done
  page "$TLS"; echo "$(t "  $TLS: сайт отвечает (nginx -> telemt -> Caddy)" "  $TLS: the site answers (nginx -> telemt -> Caddy)")"
fi
panel selftest

trap - ERR
echo
echo "$(t "ГОТОВО. Ссылки для Telegram: панель -> Пользователи -> нужный пользователь." "DONE. Telegram links: panel -> Users tab -> the user (the panel is in Russian).")"
echo "$(t "Подключение самого Telegram эта проверка не делает: проверьте ссылки с телефона." "This check does not connect Telegram itself: try the links on a phone.")"
echo "$(t "Копия прежних настроек (в ней ключи)" "Copy of the previous settings (contains keys)"): $BACKUP"
prune_backups || echo "$(t "старые копии удалить не удалось" "could not delete old copies")"

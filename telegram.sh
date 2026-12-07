#!/usr/bin/env bash
# Включает или выключает прокси для Telegram (telemt): web proxy и MTProto Fake TLS.
#   bash telegram.sh web.example.com tls.example.com
#   bash telegram.sh off
# Пока прокси включены, порт 443 принимает nginx и разводит соединения по именам.
# При ошибке всё возвращается как было.
set -Eeuo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
DATA=/var/lib/vpnpanel
ASSET=/usr/local/share/xray
MARKER=/etc/vpnpanel.telegram
TELEMT_VERSION=3.5.17
. "$HERE/lib.sh"

die() { echo "ОШИБКА: $*" >&2; exit 1; }
step() { echo; echo "== $*"; }
panel() { runuser -u vpnpanel -- env XRAY_LOCATION_ASSET="$ASSET" /usr/local/bin/vpnpanel "$@"; }

[ "$(id -u)" = 0 ] || die "запустите от root или через sudo"
[ -e /etc/vpnpanel.installed ] && [ -f "$DATA/data.json" ] || die "панель не установлена, используйте install.sh"
panel telegram >/dev/null 2>&1 || die "панель старой версии, сначала запустите update.sh"

INFO="$(panel info)"
DOMAIN="$(sed -E 's#.*https://([^/]+)/.*#\1#' <<<"$INFO")"
PANEL_PATH="$(sed -E 's#.*https://[^/]+/([0-9a-f]+)/.*#\1#' <<<"$INFO")"
read -r OLD_WEB OLD_TLS OLD_IP <<<"$(panel telegram)" || true

# Отвечает ли имя через общий порт 443 с действующим сертификатом и страницей 200.
page() { curl -fsS -m 10 -o /dev/null --resolve "$1:443:127.0.0.1" "https://$1/"; }

if [ "${1:-}" = off ] && [ $# = 1 ]; then
  [ -n "$OLD_WEB" ] || die "прокси Telegram и так выключены"
  step "Выключаю прокси Telegram"
  systemctl stop vpnpanel
  systemctl disable --now nginx vpnpanel-telemt-reload.path vpnpanel-telemt >/dev/null 2>&1 || true
  panel telegram off
  systemctl restart vpnpanel-xray
  write_caddyfile "$DOMAIN" "$PANEL_PATH"
  systemctl restart caddy vpnpanel
  rm -f "$DATA/telemt.toml"
  sleep 3
  panel selftest
  echo; echo "ГОТОВО. Прокси Telegram выключены, порт 443 снова у Xray."
  exit 0
fi

[ $# = 2 ] || die "использование: bash telegram.sh web.домен tls.домен  |  bash telegram.sh off"
WEB="$1" TLS="$2"
[ -z "$OLD_WEB" ] || die "прокси уже включены ($OLD_WEB, $OLD_TLS); сначала bash telegram.sh off"
for d in "$WEB" "$TLS"; do
  [[ "$d" =~ ^[a-z0-9.-]+\.[a-z0-9-]+$ ]] || die "имя $d: нужны строчные латинские буквы"
done
[ "$WEB" != "$TLS" ] && [ "$WEB" != "$DOMAIN" ] && [ "$TLS" != "$DOMAIN" ] || die "нужны три разных имени"
IP="$(getent ahostsv4 "$DOMAIN" | awk '{print $1; exit}')" || true
[ -n "$IP" ] || die "не удалось узнать адрес $DOMAIN"
for d in "$WEB" "$TLS"; do
  got="$(getent ahostsv4 "$d" | awk '{print $1; exit}')" || true
  [ "$got" = "$IP" ] || die "$d должен указывать на $IP, а указывает на '${got:-никуда}' (проверьте A-запись, без проксирования Cloudflare)"
done
if [ ! -e "$MARKER" ] && command -v nginx >/dev/null; then die "nginx уже установлен не этим скриптом"; fi
for p in 8445 8446 18080; do
  [ -z "$(ss -Htln "sport = :$p")" ] || die "порт $p занят (ss -tlnp)"
done

step "telemt $TELEMT_VERSION"
if ! { [ -x /usr/local/bin/telemt ] && /usr/local/bin/telemt --version 2>/dev/null | grep -q "$TELEMT_VERSION"; }; then
  TMP="$(mktemp -d)"
  F=telemt-x86_64-linux-gnu.tar.gz
  if [ -f "$HERE/$F" ] && [ -f "$HERE/$F.sha256" ]; then
    cp "$HERE/$F" "$HERE/$F.sha256" "$TMP/"
  else
    for f in "$F" "$F.sha256"; do
      curl -fsSL --retry 8 --retry-delay 3 --retry-all-errors --connect-timeout 15 \
        -o "$TMP/$f" "https://github.com/telemt/telemt/releases/download/$TELEMT_VERSION/$f"
    done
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
  apt-get update -qq
  DEBIAN_FRONTEND=noninteractive apt-get install -y -qq nginx libnginx-mod-stream >/dev/null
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
systemctl daemon-reload

BACKUP="/root/vpnpanel-backup-$(date +%Y%m%d-%H%M%S)"
(umask 077 && mkdir "$BACKUP")
cp -a "$DATA/data.json" "$DATA/xray.json" /etc/caddy/Caddyfile "$BACKUP/"

rollback() {
  trap - ERR
  set +e
  echo; echo "Не получилось. Журнал telemt:"
  journalctl -u vpnpanel-telemt -n 25 --no-pager | sed -E 's/[0-9a-f]{32,}/<скрыто>/g'
  echo "Возвращаю как было..."
  systemctl stop vpnpanel
  systemctl disable --now nginx vpnpanel-telemt-reload.path vpnpanel-telemt >/dev/null 2>&1
  cp -a "$BACKUP/data.json" "$BACKUP/xray.json" "$DATA/"
  rm -f "$DATA/telemt.toml"
  cp -a "$BACKUP/Caddyfile" /etc/caddy/Caddyfile
  systemctl restart caddy vpnpanel-xray vpnpanel
  echo "Возвращено. VPN работает по-прежнему. Пришлите вывод выше."
  exit 1
}
trap rollback ERR

step "Сертификаты для $WEB и $TLS (до 2 минут)"
write_caddyfile "$DOMAIN" "$PANEL_PATH" "$WEB" "$TLS"
systemctl restart caddy
for d in "$WEB" "$TLS"; do
  ok=
  for _ in $(seq 60); do
    # Здесь важен только сертификат: telemt ещё не запущен.
    if curl -sS -m 5 -o /dev/null --resolve "$d:8444:127.0.0.1" "https://$d:8444/" 2>/dev/null; then ok=1; break; fi
    sleep 2
  done
  [ -n "$ok" ] || { echo "Нет сертификата для $d. Проверьте A-запись и порт 80."; false; }
done

cat >"$BACKUP/nginx.conf" <<NGINX
# Создано telegram.sh. Порт 443 разводится по имени сервера (SNI), TLS здесь не расшифровывается.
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
	map \$ssl_preread_server_name \$backend {
		$WEB 127.0.0.1:8444;
		$TLS 127.0.0.1:8445;
		default 127.0.0.1:8446;
	}
	server {
		listen 443;
$(grep -q . /proc/net/if_inet6 2>/dev/null && echo "		listen [::]:443;")
		ssl_preread on;
		proxy_pass \$backend;
		proxy_connect_timeout 10s;
		proxy_timeout 1h;
	}
}
NGINX
nginx -t -q -c "$BACKUP/nginx.conf"
cp "$BACKUP/nginx.conf" /etc/nginx/nginx.conf

step "Переключаю порт 443 (VPN прервётся на несколько секунд)"
systemctl stop vpnpanel
panel telegram "$WEB" "$TLS" "$IP"
systemctl restart vpnpanel-xray
systemctl enable vpnpanel-telemt vpnpanel-telemt-reload.path nginx >/dev/null 2>&1
systemctl restart vpnpanel-telemt vpnpanel-telemt-reload.path nginx
systemctl start vpnpanel

step "Проверка"
# telemt открывает порты не сразу, поэтому каждый порт ждём до минуты.
# Если служба за это время остановилась, дальше не ждём.
wait_port() { # порт
  local svc
  for _ in $(seq 30); do
    [ -z "$(ss -Htln "sport = :$1")" ] || return 0
    for svc in vpnpanel-telemt nginx; do
      if systemctl is-failed --quiet "$svc"; then
        echo "служба $svc остановилась:"
        journalctl -u "$svc" -n 20 --no-pager | sed -E 's/[0-9a-f]{32,}/<скрыто>/g'
        return 1
      fi
    done
    sleep 2
  done
  echo "никто не слушает порт $1 (ждали 60 секунд)"
  return 1
}
for p in 443 8445 8446 18080; do wait_port "$p"; done
systemctl is-active --quiet vpnpanel-telemt
systemctl is-active --quiet nginx
for _ in $(seq 15); do page "$WEB" 2>/dev/null && break; sleep 2; done
page "$WEB"; echo "  $WEB: сайт отвечает (nginx -> Caddy -> telemt)"
for _ in $(seq 15); do page "$TLS" 2>/dev/null && break; sleep 2; done
page "$TLS"; echo "  $TLS: сайт отвечает (nginx -> telemt -> Caddy)"
panel selftest

trap - ERR
echo
echo "ГОТОВО. Ссылки для Telegram: панель -> Устройства -> нужное устройство."
echo "Подключение самого Telegram эта проверка не делает: проверьте ссылки с телефона."
echo "Копия прежних настроек (в ней ключи): $BACKUP"

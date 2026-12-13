#!/usr/bin/env bash
# Раскладывает три готовых сайта по доменам: основной, web proxy и Fake TLS.
# Прежний сайт и настройки веб-сервера сохраняются в /root; при ошибке возвращаются.
set -Eeuo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
DATA=/var/lib/vpnpanel
ASSET=/usr/local/share/xray
. "$HERE/lib.sh"

die() { echo "ОШИБКА: $*" >&2; exit 1; }
panel() { runuser -u vpnpanel -- env XRAY_LOCATION_ASSET="$ASSET" /usr/local/bin/vpnpanel "$@"; }
# Раскладывает папку сайта заново.
put() { # откуда куда
  rm -rf "$2"
  install -d -m 0755 "$2"
  cp -r "$1/." "$2/"
  chmod -R u=rwX,go=rX "$2"
}

[ "$(id -u)" = 0 ] || die "запустите от root или через sudo"
[ -f "$DATA/data.json" ] || die "панель не установлена"
[ -f "$HERE/ready/main/index.html" ] || die "готовых сайтов нет, обновите панель"

# Адрес панели секретный и не печатается.
INFO="$(panel info)"
DOMAIN="$(sed -E 's#.*https://([^/]+)/.*#\1#' <<<"$INFO")"
PANEL_PATH="$(sed -E 's#.*https://[^/]+/([0-9a-f]+)/.*#\1#' <<<"$INFO")"
read -r TG_WEB TG_TLS _ <<<"$(panel telegram)" || true
[ "${TG_TLS:-}" != - ] || TG_TLS=""

BACKUP="/root/vpnpanel-sites-$(date +%Y%m%d-%H%M%S)"
(umask 077 && mkdir "$BACKUP")
cp -a /etc/caddy/Caddyfile "$BACKUP/"
if [ -f /etc/nginx/nginx.conf ]; then cp -a /etc/nginx/nginx.conf "$BACKUP/"; fi
cp -a "$SITE" "$BACKUP/site"

rollback() {
  trap - ERR
  set +e
  echo "Не получилось, возвращаю прежний сайт..."
  cp -a "$BACKUP/Caddyfile" /etc/caddy/Caddyfile
  if [ -f "$BACKUP/nginx.conf" ]; then cp -a "$BACKUP/nginx.conf" /etc/nginx/nginx.conf; fi
  rm -rf "$SITE"; cp -a "$BACKUP/site" "$SITE"
  restart_web
  echo "Прежний сайт возвращён. Копия: $BACKUP"
  exit 1
}
trap rollback ERR

put "$HERE/ready/main" "$SITE"
if id vpnpanel >/dev/null 2>&1; then chown -R vpnpanel:vpnpanel "$SITE"; fi
if [ -n "${TG_WEB:-}" ]; then put "$HERE/ready/web" "$SITES/$TG_WEB"; fi
if [ -n "${TG_TLS:-}" ]; then put "$HERE/ready/tls" "$SITES/$TG_TLS"; fi
write_web "$DOMAIN" "$PANEL_PATH" "${TG_WEB:-}" "${TG_TLS:-}"
restart_web
# Домен web proxy отдаёт сайт через telemt: ему нужны новые настройки.
if [ -n "${TG_WEB:-}" ]; then
  panel render
  systemctl try-restart vpnpanel-telemt
fi

for d in "$DOMAIN" ${TG_WEB:-} ${TG_TLS:-}; do
  page="$(curl -fsS -m 20 --retry 10 --retry-delay 2 --retry-all-errors --resolve "$d:443:127.0.0.1" "https://$d/")"
  echo "$d: $(sed -n 's:.*<title>\(.*\)</title>.*:\1:p' <<<"$page")"
done
trap - ERR
prune_backups || true
echo "ГОТОВО. Прежний сайт сохранён в $BACKUP"

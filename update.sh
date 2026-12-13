#!/usr/bin/env bash
# Обновляет установленную панель. Ключи, устройства, пароль и адрес сохраняются.
# При ошибке возвращает прежнюю версию.
set -Eeuo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
DATA=/var/lib/vpnpanel
ASSET=/usr/local/share/xray
. "$HERE/lib.sh"

die() { echo "ОШИБКА: $*" >&2; exit 1; }
panel() { runuser -u vpnpanel -- env XRAY_LOCATION_ASSET="$ASSET" /usr/local/bin/vpnpanel "$@"; }

[ "$(id -u)" = 0 ] || die "запустите от root или через sudo"
[ -e /etc/vpnpanel.installed ] && [ -f "$DATA/data.json" ] || die "панель не установлена, используйте install.sh"

INFO="$(panel info)"
DOMAIN="$(sed -E 's#.*https://([^/]+)/.*#\1#' <<<"$INFO")"
PANEL_PATH="$(sed -E 's#.*https://[^/]+/([0-9a-f]+)/.*#\1#' <<<"$INFO")"

BACKUP="/root/vpnpanel-backup-$(date +%Y%m%d-%H%M%S)"
(umask 077 && mkdir "$BACKUP")
cp -a /usr/local/bin/vpnpanel "$DATA/data.json" "$DATA/xray.json" /etc/caddy/Caddyfile "$BACKUP/"
cp -a "$SITE" "$BACKUP/site"
if [ -f /etc/nginx/nginx.conf ]; then cp -a /etc/nginx/nginx.conf "$BACKUP/nginx.conf"; fi
if [ -f "$SITE_SUM" ]; then cp -a "$SITE_SUM" "$BACKUP/site.sha256"; fi

# Если прокси Telegram включены старой схемой, новая версия панели с ней не сработает.
if grep -q '"telegram_web"' "$DATA/data.json" && ! grep -q "proxy_protocol on" /etc/nginx/nginx.conf 2>/dev/null; then
  die "сначала выключите прокси (bash telegram.sh off), потом update.sh и включите их снова"
fi

HAD_HY2=0
if [ -f /etc/systemd/system/vpnpanel-hy2.service ]; then HAD_HY2=1; fi

rollback() {
  trap - ERR
  set +e
  echo; echo "Обновление не удалось, возвращаю прежнюю версию..."
  install -m 0755 "$BACKUP/vpnpanel" /usr/local/bin/vpnpanel
  restore_data "$BACKUP" "$DATA"
  cp -a "$BACKUP/Caddyfile" /etc/caddy/Caddyfile
  rm -rf "$SITE"; cp -a "$BACKUP/site" "$SITE"
  if [ -f "$BACKUP/site.sha256" ]; then cp -a "$BACKUP/site.sha256" "$SITE_SUM"; else rm -f "$SITE_SUM"; fi
  if [ "$HAD_HY2" = 0 ]; then
    systemctl disable --now vpnpanel-hy2-reload.path vpnpanel-hy2 vpnpanel-cert.timer 2>/dev/null
    rm -f "$DATA/hy2.yaml"
  fi
  if [ -f "$BACKUP/nginx.conf" ]; then cp -a "$BACKUP/nginx.conf" /etc/nginx/nginx.conf; fi
  restart_web
  systemctl restart vpnpanel vpnpanel-xray
  echo "Прежняя версия возвращена. Пришлите вывод выше. Копия: $BACKUP"
  exit 1
}
trap rollback ERR

if [ "$HAD_HY2" = 1 ]; then
  echo "== Hysteria 2 (официальный сервер)"
  setup_hysteria "$DOMAIN" "$HERE"
fi

echo "== Новая версия панели и настройки Xray"
install -m 0755 "$HERE/vpnpanel" /usr/local/bin/vpnpanel
panel render
if [ "$HAD_HY2" = 1 ]; then start_hysteria; fi

echo "== Сайт и веб-сервер"
install_site "$HERE"
install_ready "$HERE"
read -r TG_WEB TG_TLS _ <<<"$(panel telegram)" || true
[ "${TG_TLS:-}" != - ] || TG_TLS=""
write_web "$DOMAIN" "$PANEL_PATH" "$TG_WEB" "$TG_TLS"
restart_web
systemctl restart vpnpanel vpnpanel-xray
sleep 3
curl -fsS -m 20 --retry 10 --retry-delay 2 --retry-all-errors -o /dev/null \
  --resolve "$DOMAIN:8444:127.0.0.1" "https://$DOMAIN:8444/"

echo "== Самопроверка включённых профилей на порту 443"
panel selftest

trap - ERR
echo "== Помощник панели"
setup_helper "$HERE"
if command -v ufw >/dev/null && ufw status | grep -q "^Status: active"; then
  ufw delete allow 8443/tcp >/dev/null 2>&1 || true
fi
echo
echo "ГОТОВО. Ключи, пароль и адрес прежние."
echo "Что нового: см. CHANGELOG.md"
echo "Копия прежней версии (в ней секретные ключи): $BACKUP"
prune_backups || echo "старые копии удалить не удалось"

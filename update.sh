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

read -r TG_WEB TG_TLS _ <<<"$(panel telegram)" || true
[ "${TG_TLS:-}" != - ] || TG_TLS=""

# Если прокси Telegram включены старой схемой, новая версия панели с ней не сработает.
if grep -q '"telegram_web"' "$DATA/data.json" && ! grep -q "proxy_protocol on" /etc/nginx/nginx.conf 2>/dev/null; then
  die "сначала выключите прокси (bash telegram.sh off), потом update.sh и включите их снова"
fi

# До 0.72 веб-сервером по умолчанию был Caddy: такой сервер переводится на Nginx.
FROM_CADDY=0
if systemctl is-enabled --quiet caddy 2>/dev/null; then
  FROM_CADDY=1
  grep -q acme-challenge /etc/caddy/Caddyfile ||
    die "эта версия панели слишком старая для перехода на Nginx: сначала git checkout 3b468f9 && sudo bash update.sh (версия 0.71) && git checkout main"
fi

BACKUP="/root/vpnpanel-backup-$(date +%Y%m%d-%H%M%S)"
(umask 077 && mkdir "$BACKUP")
cp -a /usr/local/bin/vpnpanel "$DATA/data.json" "$DATA/xray.json" "$BACKUP/"
cp -a "$SITE" "$BACKUP/site"
if [ -f /etc/nginx/nginx.conf ]; then cp -a /etc/nginx/nginx.conf "$BACKUP/nginx.conf"; fi
if [ -f "$SITE_SUM" ]; then cp -a "$SITE_SUM" "$BACKUP/site.sha256"; fi
if [ -d "$READY" ]; then cp -a "$READY" "$BACKUP/ready"; fi
save_system "$BACKUP"

HAD_HY2=0
if [ -f /etc/systemd/system/vpnpanel-hy2.service ]; then HAD_HY2=1; fi

rollback() {
  trap - ERR
  trap '' INT TERM # откат не прерывать
  set +e
  echo; echo "Обновление не удалось, возвращаю прежнюю версию..."
  install -m 0755 "$BACKUP/vpnpanel" /usr/local/bin/vpnpanel
  restore_data "$BACKUP" "$DATA"
  rm -rf "$SITE"; cp -a "$BACKUP/site" "$SITE"
  # Скрипты готовых сайтов тоже прежние: новые знают только nginx.
  if [ -d "$BACKUP/ready" ]; then rm -rf "$READY"; cp -a "$BACKUP/ready" "$READY"; fi
  if [ -f "$BACKUP/site.sha256" ]; then cp -a "$BACKUP/site.sha256" "$SITE_SUM"; else rm -f "$SITE_SUM"; fi
  if [ "$HAD_HY2" = 0 ]; then
    systemctl disable --now vpnpanel-hy2-reload.path vpnpanel-hy2 vpnpanel-cert.timer 2>/dev/null
    rm -f "$DATA/hy2.yaml"
  fi
  restore_system "$BACKUP"
  systemctl daemon-reload
  if [ -f "$BACKUP/nginx.conf" ]; then cp -a "$BACKUP/nginx.conf" /etc/nginx/nginx.conf; fi
  if [ "$FROM_CADDY" = 1 ]; then
    # Порт 80 освобождается для Caddy; прокси Telegram остаётся у nginx.
    if [ -n "${TG_WEB:-}" ]; then systemctl restart nginx; else systemctl disable --now nginx >/dev/null 2>&1; fi
    systemctl enable caddy >/dev/null 2>&1
    systemctl restart caddy
  else
    restart_web
  fi
  for f in vpnpanel-cert vpnpanel-tg-cert; do
    if tar -tf "$BACKUP/system.tar" | grep -qx "usr/local/sbin/$f"; then systemctl start "$f.service"; fi
  done
  systemctl restart vpnpanel vpnpanel-xray
  if [ "$HAD_HY2" = 1 ]; then systemctl try-restart vpnpanel-hy2; fi
  echo "Прежняя версия возвращена. Пришлите вывод выше. Копия: $BACKUP"
  exit 1
}
guard rollback "$BACKUP/update.log"

# Пакеты ставятся с обычными правами файлов: помощник панели работает с umask 027.
mask="$(umask)"
umask 022
if [ "$FROM_CADDY" = 1 ]; then
  echo "== Переход с Caddy на Nginx: пакеты и сертификаты (Caddy пока работает)"
  ensure_nginx
  ensure_certbot
  for d in "$DOMAIN" "$TG_WEB" "$TG_TLS"; do
    if [ -n "$d" ]; then web_cert "$d"; fi
  done
else
  ensure_certbot
fi
umask "$mask"

if [ "$HAD_HY2" = 1 ]; then
  echo "== Hysteria 2 (официальный сервер)"
  setup_hysteria "$DOMAIN" "$HERE"
fi

echo "== Новая версия панели и настройки Xray"
# Из кнопки панели сборка уже проверена (maintain.sh); при ручном запуске проверяем здесь.
[ "${AIRGATE_VERIFIED:-}" = 1 ] || fetch_release "$HERE" || die "подпись сборки не прошла проверку, обновление остановлено"
install -m 0755 "$HERE/vpnpanel" /usr/local/bin/vpnpanel
panel render
if [ "$HAD_HY2" = 1 ]; then start_hysteria; fi

echo "== Сайт и веб-сервер"
install_site "$HERE"
install_ready "$HERE"
write_web "$DOMAIN" "$PANEL_PATH" "$TG_WEB" "$TG_TLS"
if [ "$FROM_CADDY" = 1 ]; then
  echo "== Переключаю на Nginx (связь прервётся на несколько секунд)"
  systemctl disable --now caddy >/dev/null 2>&1
fi
systemctl enable nginx >/dev/null 2>&1
restart_web
if [ -n "$TG_WEB" ]; then
  write_tg_cert_script
  systemctl start vpnpanel-tg-cert.service
fi
systemctl restart vpnpanel vpnpanel-xray
sleep 3

echo "== Проверка сайтов, панели и профилей на порту 443"
check_web "$DOMAIN" "$PANEL_PATH" "$TG_WEB" "$TG_TLS"
panel selftest

echo "== Помощник панели"
setup_helper "$HERE"
unguard
rm -f /etc/vpnpanel.web
if dpkg -s caddy 2>/dev/null | grep -q "^Status: install ok installed"; then
  # Настройки и сертификаты Caddy остаются на диске: их удаляет airgate-uninstall.
  DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=l apt-get remove -y -qq caddy >/dev/null ||
    echo "пакет caddy удалить не удалось; он выключен и не мешает"
fi
if command -v ufw >/dev/null && ufw status | grep -q "^Status: active"; then
  ufw delete allow 8443/tcp >/dev/null 2>&1 || true
fi
echo
echo "ГОТОВО. Ключи, пароль и адрес прежние."
echo "Что нового: см. CHANGELOG.md"
echo "Копия прежней версии (в ней секретные ключи): $BACKUP"
prune_backups || echo "старые копии удалить не удалось"

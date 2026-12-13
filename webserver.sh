#!/usr/bin/env bash
# Переключает веб-сервер: bash webserver.sh nginx | caddy
# Сайты, панель, подписки и профиль XHTTP+TLS остаются на прежних адресах.
# Если что-то не отвечает, всё возвращается как было.
set -Eeuo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
DATA=/var/lib/vpnpanel
ASSET=/usr/local/share/xray
. "$HERE/lib.sh"

die() { echo "$(t ОШИБКА ERROR): $*" >&2; exit 1; }
step() { echo; echo "== $*"; }
panel() { runuser -u vpnpanel -- env XRAY_LOCATION_ASSET="$ASSET" UI_LANG="${UI_LANG:-ru}" /usr/local/bin/vpnpanel "$@"; }

TARGET="${1:-}"
[ "$TARGET" = nginx ] || [ "$TARGET" = caddy ] || die "bash webserver.sh nginx|caddy"
[ "$(id -u)" = 0 ] || die "$(t "запустите от root или через sudo" "run as root or with sudo")"
[ -f "$DATA/data.json" ] || die "$(t "панель не установлена" "the panel is not installed")"
FROM="$(web_server)"
[ "$FROM" != "$TARGET" ] || { echo "$(t "Уже включён $TARGET." "$TARGET is already on.")"; exit 0; }

# Адрес панели секретный и не печатается.
INFO="$(panel info)"
DOMAIN="$(sed -E 's#.*https://([^/]+)/.*#\1#' <<<"$INFO")"
PANEL_PATH="$(sed -E 's#.*https://[^/]+/([0-9a-f]+)/.*#\1#' <<<"$INFO")"
read -r TG_WEB TG_TLS _ <<<"$(panel telegram)" || true
[ "${TG_TLS:-}" != - ] || TG_TLS=""
NAMES=("$DOMAIN" ${TG_WEB:+"$TG_WEB"} ${TG_TLS:+"$TG_TLS"})

# Код ответа по имени: запрос идёт тем же путём, что и снаружи.
code() { curl -s -m 10 -o /dev/null -w '%{http_code}' --resolve "$1:443:127.0.0.1" --resolve "$1:80:127.0.0.1" "$2" || true; }
expect() { # имя адрес код что
  local got="" _
  for _ in $(seq 30); do
    got="$(code "$1" "$2")"
    [ "$got" != "$3" ] || { echo "  $4: $got"; return 0; }
    sleep 2
  done
  echo "  $4: $(t "ответ $got вместо $3" "got $got instead of $3")"
  return 1
}
check() {
  local d
  for d in "${NAMES[@]}"; do
    expect "$d" "https://$d/" 200 "$(t "сайт $d" "site $d")" || return 1
  done
  expect "$DOMAIN" "https://$DOMAIN/no-such-page-$RANDOM" 404 "$(t "страница 404" "404 page")" || return 1
  expect "$DOMAIN" "http://$DOMAIN/" 308 "$(t "переход с HTTP" "HTTP redirect")" || return 1
  expect "$DOMAIN" "https://$DOMAIN/$PANEL_PATH/" 200 "$(t "панель" "panel")" || return 1
  panel selftest
}

# Копирует сертификат нынешнего веб-сервера для Hysteria и прокси Telegram.
certs() {
  if [ -f /usr/local/sbin/vpnpanel-cert ]; then write_hy2_cert_script; systemctl start vpnpanel-cert.service; fi
  if [ -n "${TG_WEB:-}" ]; then write_tg_cert_script; systemctl start vpnpanel-tg-cert.service; fi
}

BACKUP="/root/vpnpanel-web-$(date +%Y%m%d-%H%M%S)"
(umask 077 && mkdir "$BACKUP")
cp -a /etc/caddy/Caddyfile "$BACKUP/"
if [ -f /etc/nginx/nginx.conf ]; then cp -a /etc/nginx/nginx.conf "$BACKUP/"; fi

# Запускает прежний веб-сервер с прежними настройками.
rollback() {
  trap - ERR
  set +e
  echo; echo "$(t "Не получилось, возвращаю $FROM..." "It failed, going back to $FROM...")"
  cp -a "$BACKUP/Caddyfile" /etc/caddy/Caddyfile
  if [ "$FROM" = caddy ]; then
    rm -f "$WEB_MARK"
    if [ -n "${TG_WEB:-}" ]; then
      cp -a "$BACKUP/nginx.conf" /etc/nginx/nginx.conf; systemctl restart nginx
    else
      systemctl disable --now nginx >/dev/null 2>&1
    fi
    systemctl enable caddy >/dev/null 2>&1; systemctl restart caddy
  else
    echo nginx >"$WEB_MARK"
    systemctl disable --now caddy >/dev/null 2>&1
    cp -a "$BACKUP/nginx.conf" /etc/nginx/nginx.conf
    systemctl enable nginx >/dev/null 2>&1; systemctl restart nginx
  fi
  certs
  echo "$(t "Возвращено. Пришлите вывод выше." "Restored. Send the output above.")"
  exit 1
}

if [ "$TARGET" = nginx ]; then
  step "$(t "Пакеты Nginx и certbot" "Nginx and certbot packages")"
  ensure_nginx
  ensure_certbot
  trap rollback ERR
  step "$(t "Сертификаты (пока работает Caddy)" "Certificates (Caddy is still serving)")"
  write_caddyfile "$DOMAIN" "$PANEL_PATH" "${TG_WEB:-}" "${TG_TLS:-}"
  systemctl restart caddy
  sleep 2
  for d in "${NAMES[@]}"; do web_cert "$d"; done
  nginx_conf "$DOMAIN" "$PANEL_PATH" "${TG_WEB:-}" "${TG_TLS:-}" yes >"$BACKUP/nginx.new"
  nginx -t -q -c "$BACKUP/nginx.new"
  step "$(t "Переключаю на Nginx (связь прервётся на несколько секунд)" "Switching to Nginx (the connection drops for a few seconds)")"
  echo nginx >"$WEB_MARK"
  systemctl disable --now caddy >/dev/null 2>&1
  install -m 0644 "$BACKUP/nginx.new" /etc/nginx/nginx.conf
  systemctl enable nginx >/dev/null 2>&1
  systemctl restart nginx
else
  trap rollback ERR
  step "$(t "Переключаю на Caddy (связь прервётся на несколько секунд)" "Switching to Caddy (the connection drops for a few seconds)")"
  rm -f "$WEB_MARK"
  write_caddyfile "$DOMAIN" "$PANEL_PATH" "${TG_WEB:-}" "${TG_TLS:-}"
  # Порт 80 освобождается; прокси Telegram у nginx остаётся.
  if [ -n "${TG_WEB:-}" ]; then
    write_nginx "$DOMAIN" "$PANEL_PATH" "$TG_WEB" "${TG_TLS:-}" ""
    systemctl restart nginx
  else
    systemctl disable --now nginx >/dev/null 2>&1
  fi
  systemctl enable caddy >/dev/null 2>&1
  systemctl restart caddy
  for _ in $(seq 60); do
    if curl -sS -m 5 -o /dev/null --resolve "$DOMAIN:8444:127.0.0.1" "https://$DOMAIN:8444/" 2>/dev/null; then break; fi
    sleep 2
  done
fi

step "$(t "Проверка сайтов, панели и профилей" "Checking the sites, the panel and the profiles")"
certs
check
trap - ERR
echo
echo "$(t "ГОТОВО. Веб-сервер: $TARGET. Копия прежних настроек" "DONE. Web server: $TARGET. Copy of the previous settings"): $BACKUP"

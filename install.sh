#!/usr/bin/env bash
# Установка бета-версии панели на чистый сервер: sudo bash install.sh [файл-настроек.json]
# Домены спрашиваются по ходу. Без терминала: sudo bash install.sh ДОМЕН [файл-настроек.json]
set -euo pipefail

XRAY_VERSION="v26.11.9"
DOMAIN="${1:-}"
BACKUP="${2:-}"
if [[ "$DOMAIN" == *.json ]]; then BACKUP="$DOMAIN" DOMAIN=""; fi
HERE="$(cd "$(dirname "$0")" && pwd)"
DATA=/var/lib/vpnpanel
ASSET=/usr/local/share/xray
MARKER=/etc/vpnpanel.installed
. "$HERE/lib.sh"
export DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=l # пакеты ставятся без окон на английском

die() { echo "ОШИБКА: $*" >&2; exit 1; }
step() { echo; echo "== $*"; }
panel() { runuser -u vpnpanel -- env XRAY_LOCATION_ASSET="$ASSET" /usr/local/bin/vpnpanel "$@"; }

step "Проверки (пока ничего не меняется)"
[ "$(id -u)" = 0 ] || die "запустите через sudo"
[ "$(uname -m)" = x86_64 ] || die "нужен сервер amd64 (x86_64)"
. /etc/os-release
case "$ID $VERSION_ID" in "ubuntu 26.04" | "ubuntu 24.04") ;; *) die "нужна Ubuntu 26.04 или 24.04, а здесь $PRETTY_NAME" ;; esac
[ ! -e "$MARKER" ] || die "панель уже устанавливалась; сначала sudo bash uninstall.sh"
for c in xray caddy nginx x-ui; do
  ! command -v "$c" >/dev/null || die "уже установлен $c; нужен чистый сервер"
done
[ ! -d /usr/local/x-ui ] || die "найдена 3x-ui; нужен чистый сервер"
for p in 80 443 8444 2096 2097; do
  [ -z "$(ss -Htln "sport = :$p")" ] || die "порт $p занят (sudo ss -tlnp)"
done
[ -z "$BACKUP" ] || [ -f "$BACKUP" ] || die "нет файла $BACKUP"

# Все вопросы задаются здесь, до любых изменений.
if [ -z "$DOMAIN" ]; then
  [ -t 0 ] || die "нет терминала для вопросов: sudo bash install.sh example.com"
  echo "Домены уже должны указывать на этот сервер (A-запись)."
  ask_domain DOMAIN "Основной домен (VPN, панель, подписка)" "" ""
else
  DOMAIN="$(clean_domain "$DOMAIN")"
  why="$(domain_problem "$DOMAIN" "")"
  [ -z "$why" ] || die "$why"
fi
if [ -n "$BACKUP" ]; then
  grep -qE "\"domain\": ?\"$DOMAIN\"" "$BACKUP" || die "в файле настроек другой домен"
fi
RESOLVED="$(resolve "$DOMAIN")"
case " $(hostname -I) " in
  *" $RESOLVED "*) ;;
  *) echo "ВНИМАНИЕ: домен указывает на $RESOLVED, этого адреса нет на интерфейсах сервера." ;;
esac
WEB="" TLS=""
if [ -t 0 ]; then
  echo "Для прокси Telegram нужны ещё два домена на этот же сервер. Нажмите Enter, чтобы пропустить."
  ask_domain WEB "Домен web-прокси Telegram" "$RESOLVED" optional "$DOMAIN"
  [ -z "$WEB" ] || ask_domain TLS "Домен MTProto Fake TLS" "$RESOLVED" optional "$DOMAIN" "$WEB"
  if [ -n "$WEB" ] && [ -z "$TLS" ]; then
    echo "Нужны оба домена, прокси Telegram не ставлю."
    WEB=""
  fi
fi

trap 'echo; echo "Установка прервана. Пришлите вывод выше. Очистка: sudo bash $HERE/uninstall.sh"' ERR

step "Пакеты"
touch "$MARKER"
apt-get update -qq
DEBIAN_FRONTEND=noninteractive apt-get install -y -qq caddy qrencode curl unzip >/dev/null

step "Xray $XRAY_VERSION (официальный установщик XTLS)"
TMP="$(mktemp -d)"
if [ -f "$HERE/install-release.sh" ] && [ -f "$HERE/Xray-linux-64.zip" ]; then
  echo "Ставлю из файлов, положенных рядом с install.sh"
  bash "$HERE/install-release.sh" install --local "$HERE/Xray-linux-64.zip"
else
  curl -fsSL --retry 8 --retry-delay 3 --retry-all-errors --connect-timeout 15 \
    -o "$TMP/install-release.sh" https://github.com/XTLS/Xray-install/raw/main/install-release.sh
  bash "$TMP/install-release.sh" install --version "$XRAY_VERSION"
fi
systemctl disable --now xray >/dev/null 2>&1 || true

step "Пользователи и файлы"
id vpnpanel >/dev/null 2>&1 || useradd --system --user-group --no-create-home --shell /usr/sbin/nologin vpnpanel
id vpnpanel-xray >/dev/null 2>&1 || useradd --system --user-group --no-create-home --shell /usr/sbin/nologin vpnpanel-xray
install -m 0755 "$HERE/vpnpanel" /usr/local/bin/vpnpanel
install -d -m 0750 -o vpnpanel -g vpnpanel "$DATA"
install -d -m 2750 -o vpnpanel-xray -g vpnpanel /var/log/vpnpanel
if [ -n "$BACKUP" ]; then
  install -m 0600 -o vpnpanel -g vpnpanel "$BACKUP" "$DATA/restore.json"
  panel restore "$DATA/restore.json"
  rm -f "$DATA/restore.json"
  if [ -n "$(panel telegram)" ]; then
    panel telegram off
    [ -n "$WEB" ] || echo "Прокси Telegram включите после установки: bash telegram.sh web.домен tls.домен"
  fi
else
  echo "---------- СОХРАНИТЕ ЭТИ ДВЕ СТРОКИ ----------"
  INIT="$(panel init "$DOMAIN")"
  echo "$INIT"
  echo "----------------------------------------------"
fi
PANEL_PATH="$(panel info | sed -E 's#.*https://[^/]+/([0-9a-f]+)/.*#\1#')"

step "Сайт и сертификат"
install_site "$HERE"
install_ready "$HERE"
write_caddyfile "$DOMAIN" "$PANEL_PATH"
if command -v ufw >/dev/null && ufw status | grep -q "^Status: active"; then
  for p in 80 443; do ufw allow "$p/tcp" >/dev/null; done
fi
systemctl enable caddy >/dev/null 2>&1
systemctl restart caddy

step "Службы"
cat > /etc/systemd/system/vpnpanel.service <<UNIT
[Unit]
Description=VPN panel
After=network-online.target
Wants=network-online.target

[Service]
User=vpnpanel
Environment=XRAY_LOCATION_ASSET=$ASSET
ExecStart=/usr/local/bin/vpnpanel serve
Restart=on-failure
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=$DATA

[Install]
WantedBy=multi-user.target
UNIT
cat > /etc/systemd/system/vpnpanel-xray.service <<UNIT
[Unit]
Description=Xray for VPN panel
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=0

[Service]
User=vpnpanel-xray
SupplementaryGroups=vpnpanel
UMask=0027
Environment=XRAY_LOCATION_ASSET=$ASSET
ExecStart=/usr/local/bin/xray run -c $DATA/xray.json
Restart=on-failure
RestartSec=2
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=/var/log/vpnpanel
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
UNIT
cat > /usr/local/sbin/vpnpanel-reload <<'SH'
#!/bin/sh
# Повторяет перезапуск, если настройки снова изменились во время него.
f=/var/lib/vpnpanel/xray.json
while :; do
  a=$(sha256sum "$f")
  systemctl restart vpnpanel-xray || exit 1
  [ "$a" = "$(sha256sum "$f")" ] && break
done
SH
chmod 0755 /usr/local/sbin/vpnpanel-reload
cat > /etc/systemd/system/vpnpanel-reload.service <<'UNIT'
[Unit]
Description=Restart Xray after config change
StartLimitIntervalSec=0

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/vpnpanel-reload
UNIT
cat > /etc/systemd/system/vpnpanel-reload.path <<UNIT
[Unit]
Description=Watch Xray config

[Path]
PathChanged=$DATA/xray.json

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable --now vpnpanel-xray vpnpanel vpnpanel-reload.path >/dev/null 2>&1

step "Ждём сертификат (до 2 минут)"
OK=
for _ in $(seq 60); do
  if curl -fsS -m 5 -o /dev/null --resolve "$DOMAIN:8444:127.0.0.1" "https://$DOMAIN:8444/" 2>/dev/null; then OK=1; break; fi
  sleep 2
done
[ -n "$OK" ] || { echo "Сертификат не получен. Проверьте A-запись и порт 80. Журнал:"; journalctl -u caddy -n 30 --no-pager; false; }

step "Hysteria 2"
setup_hysteria "$DOMAIN" "$HERE"
panel render
start_hysteria
setup_helper "$HERE"

step "Самопроверка трёх профилей"
systemctl restart vpnpanel-xray
sleep 2
if panel selftest; then
  echo; echo "ГОТОВО."
else
  echo; echo "Установлено, но самопроверка не прошла. Пришлите вывод выше и:"
  echo "  sudo journalctl -u vpnpanel-xray -n 40 --no-pager; sudo tail -n 40 /var/log/vpnpanel/xray-error.log"
fi
if [ -n "$WEB" ]; then
  step "Прокси для Telegram"
  bash "$HERE/telegram.sh" "$WEB" "$TLS" ||
    echo "Прокси Telegram не включились, панель при этом работает. Повторить: sudo bash $HERE/telegram.sh $WEB $TLS"
fi
echo
if [ -n "${INIT:-}" ]; then echo "$INIT"; else panel info; fi
rm -rf "$TMP"

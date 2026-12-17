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

# Язык выбирается первым. UI_LANG=ru или en пропускает вопрос.
if [ -z "${UI_LANG:-}" ] && [ -t 0 ]; then
  echo "Язык установки / Installation language:"
  echo "  1) Русский"
  echo "  2) English"
  read -r -p "[1]: " answer
  case "$answer" in 2 | en | EN) UI_LANG=en ;; *) UI_LANG=ru ;; esac
fi
export UI_LANG="${UI_LANG:-ru}"

die() { echo "$(t ОШИБКА ERROR): $*" >&2; exit 1; }
step() { echo; echo "== $*"; }
panel() { runuser -u vpnpanel -- env XRAY_LOCATION_ASSET="$ASSET" UI_LANG="$UI_LANG" /usr/local/bin/vpnpanel "$@"; }

step "$(t "Проверки (пока ничего не меняется)" "Checks (nothing is changed yet)")"
[ "$(id -u)" = 0 ] || die "$(t "запустите через sudo" "run with sudo")"
[ "$(uname -m)" = x86_64 ] || die "$(t "нужен сервер amd64 (x86_64)" "an amd64 (x86_64) server is required")"
. /etc/os-release
case "$ID $VERSION_ID" in "ubuntu 26.04" | "ubuntu 24.04") ;; *) die "$(t "нужна Ubuntu 26.04 или 24.04, а здесь $PRETTY_NAME" "Ubuntu 26.04 or 24.04 is required, this is $PRETTY_NAME")" ;; esac
[ ! -e "$MARKER" ] || die "$(t "панель уже устанавливалась; сначала sudo airgate-uninstall (или sudo bash uninstall.sh)" "the panel was installed before; run sudo airgate-uninstall (or sudo bash uninstall.sh) first")"
for c in xray nginx x-ui; do
  ! command -v "$c" >/dev/null || die "$(t "уже установлен $c; нужен чистый сервер" "$c is already installed; a clean server is required")"
done
[ ! -d /usr/local/x-ui ] || die "$(t "найдена 3x-ui; нужен чистый сервер" "3x-ui found; a clean server is required")"
for p in 80 443 8444 8447 2096 2097 2098; do
  [ -z "$(ss -Htln "sport = :$p")" ] || die "$(t "порт $p занят (sudo ss -tlnp)" "port $p is busy (sudo ss -tlnp)")"
done
[ -z "$BACKUP" ] || [ -f "$BACKUP" ] || die "$(t "нет файла $BACKUP" "no such file: $BACKUP")"

# Все вопросы задаются здесь, до любых изменений.
if [ -z "$DOMAIN" ]; then
  [ -t 0 ] || die "$(t "нет терминала для вопросов: sudo bash install.sh example.com" "no terminal for questions: sudo bash install.sh example.com")"
  echo "$(t "Домены уже должны указывать на этот сервер (A-запись)." "The domains must already point to this server (A record).")"
  ask_domain DOMAIN "$(t "Основной домен (VPN, панель, подписка)" "Main domain (VPN, panel, subscription)")" "" ""
else
  DOMAIN="$(clean_domain "$DOMAIN")"
  why="$(domain_problem "$DOMAIN" "")"
  [ -z "$why" ] || die "$why"
fi
if [ -n "$BACKUP" ]; then
  grep -qE "\"domain\": ?\"$DOMAIN\"" "$BACKUP" || die "$(t "в файле настроек другой домен" "the settings file is for another domain")"
fi
RESOLVED="$(resolve "$DOMAIN")"
case " $(hostname -I) " in
  *" $RESOLVED "*) ;;
  *) echo "$(t "ВНИМАНИЕ: домен указывает на $RESOLVED, этого адреса нет на интерфейсах сервера." "WARNING: the domain points to $RESOLVED, which is not an address of this server.")" ;;
esac
echo
echo "$(t "Ответы: yes или no (y или n), Enter: ответ заглавной буквой." "Answer yes or no (y or n); Enter takes the capital letter.")"
echo "$(t "Что поставить сразу. Протоколы можно добавить позже из панели." "What to install now. Protocols can be added later in the panel.")"
ask_yes WITH_HY2 "$(t "Hysteria 2 (быстро)" "Hysteria 2 (quick)")" yes
ask_yes WITH_AWG "$(t "AmneziaWG (модуль ядра, несколько минут)" "AmneziaWG (kernel module, several minutes)")" no
ask_yes WITH_TG "$(t "Прокси Telegram, telemt (нужен ещё один домен)" "Telegram proxy, telemt (needs one more domain)")" no
WEB=""
if [ "$WITH_TG" = yes ] && [ -t 0 ]; then
  echo "$(t "Домен прокси должен указывать на этот же сервер. Enter: не ставить прокси." "The proxy domain must point to this server. Enter: do not install the proxy.")"
  ask_domain WEB "$(t "Домен web-прокси Telegram" "Domain of the Telegram web proxy")" "$RESOLVED" optional "$DOMAIN"
fi
if [ -z "$BACKUP" ]; then
  ask_yes WITH_BACKUP "$(t "Раз в сутки копировать настройки на сервере (в копиях секретные ключи)" "Copy the settings on the server daily (the copies hold secret keys)")" no
fi

trap 'echo; echo "$(t "Установка прервана. Пришлите вывод выше. Очистка" "Installation stopped. Send the output above. Clean up with"): sudo airgate-uninstall"' ERR
INIT=""
trap 'show_unfinished "${INIT:-}"' EXIT

step "$(t "Пакеты" "Packages")"
touch "$MARKER"
install_uninstaller "$HERE" # доступна, даже если установка прервётся
apt-get update -qq
DEBIAN_FRONTEND=noninteractive apt-get install -y -qq qrencode curl unzip git openssl >/dev/null
ensure_nginx
ensure_certbot

step "$(t "Xray $XRAY_VERSION (официальный установщик XTLS)" "Xray $XRAY_VERSION (official XTLS installer)")"
TMP="$(mktemp -d)"
if [ -f "$HERE/install-release.sh" ] && [ -f "$HERE/Xray-linux-64.zip" ]; then
  echo "$(t "Ставлю из файлов, положенных рядом с install.sh" "Installing from the files next to install.sh")"
  bash "$HERE/install-release.sh" install --local "$HERE/Xray-linux-64.zip"
else
  fetch_xray_installer "$TMP/install-release.sh"
  bash "$TMP/install-release.sh" install --version "$XRAY_VERSION"
fi
systemctl disable --now xray >/dev/null 2>&1 || true

step "$(t "Пользователи и файлы" "Users and files")"
id vpnpanel >/dev/null 2>&1 || useradd --system --user-group --no-create-home --shell /usr/sbin/nologin vpnpanel
id vpnpanel-xray >/dev/null 2>&1 || useradd --system --user-group --no-create-home --shell /usr/sbin/nologin vpnpanel-xray
fetch_release "$HERE" || die "$(t "Подписанная сборка панели недоступна" "The signed panel build is unavailable")"
install -m 0755 "$HERE/vpnpanel" /usr/local/bin/vpnpanel
install -d -m 0750 -o vpnpanel -g vpnpanel "$DATA"
install -d -m 2750 -o vpnpanel-xray -g vpnpanel /var/log/vpnpanel
WARN=()
if [ -n "$BACKUP" ]; then
  install -m 0600 -o vpnpanel -g vpnpanel "$BACKUP" "$DATA/restore.json"
  INIT="$(panel restore "$DATA/restore.json")"
  rm -f "$DATA/restore.json"
  if [ -n "$(panel telegram)" ]; then
    panel telegram off
    [ -n "$WEB" ] || WARN+=("$(t "Прокси Telegram включите после установки: bash telegram.sh web.домен" "Turn the Telegram proxy on after the installation: bash telegram.sh web.domain")")
  fi
else
  INIT="$(panel init "$DOMAIN")" # показывается в самом конце, на чистом экране
  if [ "${WITH_BACKUP:-no}" = yes ]; then panel backups on; fi
fi
PANEL_PATH="$(panel info | sed -E 's#.*https://[^/]+/([0-9a-f]+)/.*#\1#')"

step "$(t "Сайт и сертификат" "Website and certificate")"
install_site "$HERE"
install_ready "$HERE"
write_nginx "$DOMAIN" "$PANEL_PATH" "" "" acme
if command -v ufw >/dev/null && ufw status | grep -q "^Status: active"; then
  for p in 80 443; do ufw allow "$p/tcp" >/dev/null; done
fi
systemctl enable nginx >/dev/null 2>&1
restart_web
echo "$(t "Сертификат выпускает Let's Encrypt: продолжая, вы принимаете его условия." "The certificate comes from Let's Encrypt: by continuing you accept its terms.")"
web_cert "$DOMAIN" || { echo "$(t "Сертификат не получен. Проверьте A-запись и порт 80. Журнал: /var/log/letsencrypt/letsencrypt.log" "No certificate. Check the A record and port 80. Log: /var/log/letsencrypt/letsencrypt.log")"; false; }
write_nginx "$DOMAIN" "$PANEL_PATH" "" "" yes
restart_web

step "$(t "Службы" "Services")"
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

step "$(t "Проверяем сайт" "Checking the website")"
OK=
for _ in $(seq 60); do
  if curl -fsS -m 5 -o /dev/null --resolve "$DOMAIN:8444:127.0.0.1" "https://$DOMAIN:8444/" 2>/dev/null; then OK=1; break; fi
  sleep 2
done
[ -n "$OK" ] || { echo "$(t "Сайт не отвечает. Журнал:" "The website does not answer. Log:")"; journalctl -u nginx -n 30 --no-pager; false; }

setup_helper "$HERE"

# Дополнения: неудача любого из них не отменяет установку панели.
HY2_STATE="$(t "не ставили" "not installed")" AWG_STATE="$HY2_STATE" TG_STATE="$HY2_STATE"
INSTALLED="$(t "установлено" "installed")" FAILED="$(t "не установилось" "failed")"
if [ "$WITH_HY2" = yes ]; then
  step "Hysteria 2"
  if bash -c 'set -euo pipefail; . "$1/lib.sh"; add_hysteria "$2" "$1"' _ "$HERE" "$DOMAIN"; then
    HY2_STATE="$INSTALLED"
  else
    HY2_STATE="$FAILED"
    WARN+=("$(t "Hysteria 2: повторите из панели, вкладка «Протоколы»." "Hysteria 2: retry in the panel, tab «Протоколы».")")
  fi
fi
if [ "$WITH_AWG" = yes ]; then
  step "AmneziaWG"
  systemctl stop vpnpanel # настройки меняются, пока панель не держит их в памяти
  if panel awg && systemctl start vpnpanel && /usr/local/sbin/vpnpanel-awg-setup; then
    AWG_STATE="$INSTALLED"
  else
    AWG_STATE="$FAILED"
    WARN+=("$(t "AmneziaWG: повторите из панели (если не встаёт 3.1, выберите 2.0)." "AmneziaWG: retry in the panel (choose 2.0 if 3.1 fails).")")
  fi
  systemctl start vpnpanel
fi

step "$(t "Самопроверка" "Self-test")"
systemctl restart vpnpanel-xray
sleep 2
if ! panel selftest; then
  WARN+=("$(t "Самопроверка не прошла. Пришлите журнал выше и вывод:" "The self-test failed. Send the log above and the output of:")")
  WARN+=("  sudo journalctl -u vpnpanel-xray -n 40 --no-pager; sudo tail -n 40 /var/log/vpnpanel/xray-error.log")
fi
if [ -n "$WEB" ]; then
  step "$(t "Прокси для Telegram" "Telegram proxy")"
  if bash "$HERE/telegram.sh" "$WEB"; then
    TG_STATE="$INSTALLED"
  else
    TG_STATE="$FAILED"
    WARN+=("$(t "Прокси Telegram не включился, панель работает. Повторить: sudo bash $HERE/telegram.sh $WEB" "The Telegram proxy did not start; the panel works. Retry: sudo bash $HERE/telegram.sh $WEB")")
  fi
fi
rm -rf "$TMP"

if ! systemctl is-active --quiet vpnpanel; then
  WARN+=("$(t "Панель не запустилась. Пришлите вывод:" "The panel did not start. Send the output of:") sudo journalctl -u vpnpanel -n 40 --no-pager")
fi
final_screen "$(panel info | awk '{print $NF}')" "$(printf '%s\n' "$INIT" | sed -nE 's/^(Пароль|Password): //p')"
trap - EXIT

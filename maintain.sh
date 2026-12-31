#!/usr/bin/env bash
# Задачи со страницы «Настройки». Запускает root-помощник панели:
#   check    узнать свежие версии
#   key      создать ключ для чтения репозитория панели
#   xray | hysteria | telemt | nginx | certbot    один компонент
#   all-…    подтверждённый набор, панель последней
#   modules  обновить Xray, Hysteria 2 и telemt, при сбое вернуть прежние
#   system   обновить nginx и certbot из репозитория системы
#   panel    обновить панель из репозитория (update.sh сам откатывается)
#   restart  перезапустить службы VPN и панели
set -Eeuo pipefail

DATA=${DATA:-/var/lib/vpnpanel}
OUT=${OUT:-/var/lib/vpnpanel-task}
BIN=${BIN:-/usr/local/bin}
ASSET=${ASSET:-/usr/local/share/xray}
SRC=${SRC:-/var/lib/vpnpanel-src}
GITHUB=${GITHUB:-https://github.com}
REPO=${REPO:-https://github.com/maratrubinov-creator/AirGate.git}
# Ключ сервера GitHub из их документации: подмена сервера не пройдёт.
MODULES="xray hysteria telemt"

. "${LIBSH:-$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")/lib.sh}"

panel() { runuser -u vpnpanel -- env XRAY_LOCATION_ASSET="$ASSET" "$BIN/vpnpanel" "$@"; }
fetch() { curl -fsSL --retry 5 --retry-delay 3 --retry-all-errors --connect-timeout 15 -m 300 -o "$1" "$2"; }

repo_of() {
  case "$1" in
    xray) echo XTLS/Xray-core ;;
    hysteria) echo HyNetworks/hysteria ;;
    telemt) echo telemt/telemt ;;
  esac
}

# Номер последнего выпуска без предварительных: куда ведёт releases/latest.
# Переадресации проходятся все, чтобы переименование репозитория не мешало.
latest() {
  local url tag
  url="$(curl -fsSIL --max-redirs 5 --retry 1 --connect-timeout 8 -m 15 -o /dev/null -w '%{url_effective}' "$GITHUB/$(repo_of "$1")/releases/latest")" || return 1
  [[ "$url" == */releases/tag/* ]] || return 1
  tag="${url##*/tag/}"
  tag="${tag//%2F//}"
  tag="${tag##*/}"
  tag="${tag#v}"
  [[ "$tag" =~ ^[0-9]+(\.[0-9]+)+$ ]] || return 1
  echo "$tag"
}

# Чужую программу даже о версии спрашиваем не от root.
unpriv() { if [ "$(id -u)" = 0 ]; then runuser -u nobody -- "$@"; else "$@"; fi; }
as_panel() { if [ "$(id -u)" = 0 ]; then runuser -u vpnpanel -- "$@"; else "$@"; fi; }

installed() {
  case "$1" in
    xray) unpriv "$BIN/xray" version 2>/dev/null | awk 'NR==1 {print $2}' ;;
    hysteria) unpriv "$BIN/hysteria" version 2>/dev/null | awk '$1=="Version:" {sub(/^v/, "", $2); print $2}' ;;
    telemt) unpriv "$BIN/telemt" --version 2>/dev/null | grep -oE '[0-9]+(\.[0-9]+)+' | awk 'NR==1' ;;
  esac
}

newer() { [ "$1" != "$2" ] && [ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | tail -n 1)" = "$1" ]; }

# download модуль версия папка: кладёт проверенный по контрольной сумме файл в папка/new.
download() {
  local m="$1" v="$2" t="$3" url want f
  url="$GITHUB/$(repo_of "$m")/releases/download"
  case "$m" in
    xray)
      f=Xray-linux-64.zip
      fetch "$t/$f" "$url/v$v/$f" && fetch "$t/$f.dgst" "$url/v$v/$f.dgst" || return 1
      want="$(awk 'toupper($1) ~ /^(SHA2-256|SHA256)=/ {print $NF}' "$t/$f.dgst")" ;;
    hysteria)
      f=hysteria-linux-amd64
      fetch "$t/$f" "$url/app%2Fv$v/$f" && fetch "$t/hashes.txt" "$url/app%2Fv$v/hashes.txt" || return 1
      want="$(awk '$2 ~ /(^|\/)hysteria-linux-amd64$/ {print $1}' "$t/hashes.txt")" ;;
    telemt)
      f=telemt-x86_64-linux-musl.tar.gz
      fetch "$t/$f" "$url/$v/$f" && fetch "$t/$f.sha256" "$url/$v/$f.sha256" || return 1
      want="$(awk 'NR==1 {print $1}' "$t/$f.sha256")" ;;
  esac
  [[ "$want" =~ ^[0-9a-fA-F]{64}$ ]] || { echo "в выпуске нет контрольной суммы"; return 1; }
  echo "$want  $t/$f" | sha256sum --quiet -c - || return 1
  case "$m" in
    xray) unzip -q -o "$t/$f" xray -d "$t" && mv "$t/xray" "$t/new" ;;
    hysteria) mv "$t/$f" "$t/new" ;;
    telemt) tar -xzf "$t/$f" -C "$t" telemt && mv "$t/telemt" "$t/new" ;;
  esac || return 1
  chmod 0755 "$t" "$t/new"
}

unit_of() {
  case "$1" in
    xray) echo vpnpanel-xray ;;
    hysteria) echo vpnpanel-hy2 ;;
    telemt) echo vpnpanel-telemt ;;
  esac
}

# Перезапускает службу модуля и проверяет, что она работает.
# Проверяет, что telemt открыл рабочий порт и веб-прокси отвечает через nginx.
check_telemt() {
  local ok=0 web="" _
  for _ in $(seq 30); do
    if [ -n "$(ss -Htln "sport = :18080")" ]; then ok=1; break; fi
    if systemctl is-failed --quiet vpnpanel-telemt; then return 1; fi
    sleep 2
  done
  [ "$ok" = 1 ] && systemctl is-active --quiet vpnpanel-telemt || return 1
  read -r web _ <<<"$(panel telegram 2>/dev/null || true)" || true
  if [ -n "${web:-}" ]; then
    for _ in $(seq 10); do
      curl -fsS -m 10 -o /dev/null --resolve "$web:443:127.0.0.1" "https://$web/" 2>/dev/null && return 0
      sleep 2
    done
    return 1
  fi
  return 0
}

apply() {
  local m="$1" unit
  unit="$(unit_of "$m")"
  systemctl restart "$unit" || return 1
  if [ "$m" = telemt ]; then
    check_telemt || return 1
    return 0
  fi
  sleep 3
  systemctl is-active --quiet "$unit" || return 1
  panel selftest || return 1
}

# Проверка нового Xray на текущих настройках без доступа к боевому журналу ошибок
# (у vpnpanel нет прав записи в /var/log/vpnpanel/xray-error.log, см. renderXray).
test_xray() {
  local bin="$1" out err
  out="$(as_panel bash -c '
    set -euo pipefail
    python3 -c '\''import json, sys; c = json.load(open(sys.argv[1], encoding="utf-8")); c["log"] = {"loglevel": "warning"}; json.dump(c, sys.stdout)'\'' "$1" |
      XRAY_LOCATION_ASSET="$2" "$3" run -test -c stdin:
  ' _ "$DATA/xray.json" "$ASSET" "$bin" 2>&1)" && return 0
  err="$(printf '%s\n' "$out" | grep -vE '^(Xray |A unified platform|[0-9]{4}/[0-9]{2}/[0-9]{2} .* \[(Info|Warning)\])' | tail -n 5)" || true
  if [ -n "$err" ]; then printf '%s\n' "$err"; else printf '%s\n' "$out" | tail -n 5; fi
  return 1
}

update_module() {
  local m="$1" v="$2" t running=0
  t="$(mktemp -d)"
  download "$m" "$v" "$t" || { echo "$m: не удалось скачать $v"; rm -rf "$t"; return 1; }
  if [ "$m" = xray ]; then
    test_xray "$t/new" ||
      { echo "xray $v не принимает нынешние настройки, оставляю прежний"; rm -rf "$t"; return 1; }
  fi
  if systemctl is-active --quiet "$(unit_of "$m")"; then running=1; fi
  cp -p "$BIN/$m" "$t/old" && install -m 0755 "$t/new" "$BIN/$m" || { rm -rf "$t"; return 1; }
  if [ "$running" = 1 ] && ! apply "$m"; then
    echo "$m $v не заработал, возвращаю прежний"
    install -m 0755 "$t/old" "$BIN/$m"
    apply "$m" || echo "ВНИМАНИЕ: прежний $m тоже не прошёл проверку"
    rm -rf "$t"
    return 1
  fi
  echo "$m обновлён до $v"
  rm -rf "$t"
}

do_modules() {
  local m have want failed=0
  local -a selected=("$@")
  if [ "$#" = 0 ]; then selected=(xray hysteria telemt); fi
  for m in "${selected[@]}"; do
    if [ ! -x "$BIN/$m" ]; then
      if [ "$#" != 0 ]; then echo "$m: модуль не установлен"; failed=1; break; fi
      continue
    fi
    have="$(installed "$m")" || have=""
    want="$(latest "$m")" || { echo "$m: не удалось узнать свежую версию"; failed=1; break; }
    if [ -z "$have" ]; then echo "$m: не удалось определить версию"; failed=1; break; fi
    if ! newer "$want" "$have"; then
      echo "$m $have: обновление не нужно"
      continue
    fi
    echo "== $m $have -> $want"
    update_module "$m" "$want" || { failed=1; break; }
  done
  if [ -f "$OUT/versions" ]; then
    local tmp
    tmp="$(mktemp "$OUT/.versions.XXXXXX")"
    module_snapshot <"$OUT/versions" >"$tmp"
    publish "$tmp" versions
  fi
  return "$failed"
}

# При переходах по панели не запускаем модули для определения их версий.
module_snapshot() {
  local line m have latest_version
  while IFS= read -r line; do
    m="${line%% *}"
    case "$m" in
      xray|hysteria|telemt)
        have="$(installed "$m" </dev/null)" || have=""
        read -r m latest_version _ <<<"$line"
        printf '%s %s %s\n' "$m" "${latest_version:--}" "${have:--}" ;;
      *) printf '%s\n' "$line" ;;
    esac
  done
}

# Пакеты, которые панель обновляет.
packages() { echo nginx; echo certbot; }

repo_release() { { cat "$SRC/CHANGELOG.md" 2>/dev/null || git -C "$SRC" show HEAD:CHANGELOG.md; } | tee "${1:-/dev/null}" | sed -n 's/^## \([0-9][0-9]*\.[0-9][0-9]*\(\.[0-9][0-9]*\)\{0,1\}\).*/\1/p' | awk 'NR==1'; }

# Префикс отделяет текст выпуска от полей файла версий.
release_notes() {
  awk -v version="$1" '/^## / { if (show) exit; show=($2==version && version!=""); next }
    show && NF { if ((size+=length($0))>16384) exit; print "note " $0 }'
}

# fetch_panel light: только журнал изменений (для проверки версий), без файлов и
# без огромной сборки; без слова light скачивается всё, как нужно для обновления.
fetch_panel() {
  local opts=()
  command -v git >/dev/null || DEBIAN_FRONTEND=noninteractive apt-get install -y -qq git >/dev/null || return 1
  rm -rf "$SRC"
  if [ "${1:-}" = light ]; then opts=(--filter=blob:none --no-checkout); fi
  git clone -q --depth 1 "${opts[@]}" --branch main "$REPO" "$SRC"
}

publish() { # файл имя: кладёт файл туда, где его читает панель
  chgrp vpnpanel "$1" && chmod 0640 "$1" && mv "$1" "$OUT/$2"
}

# Всё независимое спрашиваем одновременно: долгий ответ одного не задерживает остальных.
do_check() {
  local m p v have cand tmp w
  w="$(mktemp -d)"
  tmp="$(mktemp "$OUT/.versions.XXXXXX")"
  (SECONDS=0; timeout 30 apt-get update -qq -o Acquire::http::Timeout=10 -o Acquire::https::Timeout=10 -o Acquire::Retries=0 ||
    echo "список пакетов системы обновить не удалось"; echo "время: пакеты системы $SECONDS с") >"$w/apt" 2>&1 &
  for m in $MODULES; do
    [ -x "$BIN/$m" ] || continue
    (SECONDS=0; v="$(latest "$m")" || { v=-; echo "$m: не удалось узнать свежую версию"; }
      echo "$m $v" >"$w/m-$m"; echo "время: $m $SECONDS с") >"$w/log-$m" 2>&1 &
  done
  (v=-; SECONDS=0
    if timeout 60 bash -c "$(declare -f fetch_panel repo_release); SRC='$SRC' REPO='$REPO'; fetch_panel light && repo_release \"\$1\"" _ "$w/changelog" >"$w/p" 2>/dev/null; then
      v="$(cat "$w/p")"
    else echo "репозиторий панели недоступен"; fi
    rm -rf "$SRC"
    echo "panel ${v:--}" >"$w/panel"; echo "время: репозиторий панели $SECONDS с") >"$w/log-panel" 2>&1 &
  wait
  echo "checked $(date +%s)" >>"$tmp"
  for m in $MODULES; do
    if [ -f "$w/m-$m" ]; then module_snapshot <"$w/m-$m" >>"$tmp"; fi
  done
  for p in $(packages); do
    have="$(LC_ALL=C apt-cache policy "$p" | awk '$1=="Installed:" {print $2}')"
    cand="$(LC_ALL=C apt-cache policy "$p" | awk '$1=="Candidate:" {print $2}')"
    echo "$p ${have:--} ${cand:--}" >>"$tmp"
  done
  cat "$w/panel" >>"$tmp"
  if [ -s "$w/changelog" ]; then
    release_notes "$(cat "$w/p")" <"$w/changelog" >>"$tmp"
  fi
  cat "$w"/apt "$w"/log-* 2>/dev/null || true
  rm -rf "$w"
  publish "$tmp" versions
  echo "Версии проверены"
}

do_system() {
  local -a pkgs=("$@")
  apt-get update -qq
  if [ "$#" = 0 ]; then mapfile -t pkgs < <(packages); fi
  DEBIAN_FRONTEND=noninteractive apt-get install --only-upgrade -y -qq \
    -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold "${pkgs[@]}"
  if [[ " ${pkgs[*]} " == *" nginx "* ]]; then
    nginx -t -q
    systemctl restart nginx
    sleep 3
  fi
  local rc=0
  panel selftest || rc=$?
  do_check
  return "$rc"
}

# Обновление только из подписанного выпуска: сначала подпись и сумма файла из ветки
# builds, потом ровно тот коммит исходников, который указан в манифесте.
fetch_signed() {
  local w pub commit
  command -v git >/dev/null || DEBIAN_FRONTEND=noninteractive apt-get install -y -qq git >/dev/null || return 1
  pub="${RELEASE_PUB:-$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")/release.pub}"
  rm -rf "$SRC"; git init -q "$SRC"; git -C "$SRC" remote add origin "$REPO"
  w="$(mktemp -d)"
  git -C "$SRC" fetch -q --depth 1 origin builds && git -C "$SRC" archive FETCH_HEAD | tar -x -C "$w" || { rm -rf "$w"; echo "ветка builds недоступна"; return 1; }
  release_verify "$pub" "$w" || { rm -rf "$w"; echo "подпись сборки не прошла проверку, обновление остановлено"; return 1; }
  commit="$(manifest_field "$w/release.manifest" commit)"
  [[ "$commit" =~ ^[0-9a-f]{40}$ ]] || { rm -rf "$w"; echo "в манифесте нет коммита"; return 1; }
  git -C "$SRC" fetch -q --depth 1 origin "$commit" && git -C "$SRC" checkout -q FETCH_HEAD \
    && [ "$(git -C "$SRC" rev-parse HEAD)" = "$commit" ] || { rm -rf "$w"; echo "коммит из манифеста не получен"; return 1; }
  install -m 0755 "$w/vpnpanel" "$SRC/vpnpanel"
  new_version="$(manifest_field "$w/release.manifest" version)"
  rm -rf "$w"
}

do_panel() {
  local have new_version=""
  fetch_signed
  have="$("$BIN/vpnpanel" version)"
  if [ -z "$new_version" ] || ! newer "$new_version" "$have"; then
    echo "Новой версии панели нет (сейчас $have)"
    rm -rf "$SRC"
    return 0
  fi
  echo "== Панель $have -> $new_version"
  AIRGATE_VERIFIED=1 bash "$SRC/update.sh"
  rm -rf "$SRC"
}

# Файл подкачки: создаётся только если подкачки нет и хватает места.
do_swap() {
  local gb="${1:-}" free
  [[ "$gb" =~ ^(1|2|4)$ ]] || { echo "размер подкачки: 1, 2 или 4 ГБ" >&2; return 2; }
  if [ -n "$(swapon --show --noheadings 2>/dev/null)" ]; then echo "подкачка уже есть"; return 0; fi
  if [ -e /swapfile ]; then echo "/swapfile уже существует, не трогаю" >&2; return 1; fi
  free="$(df -BG --output=avail / | tail -n 1 | tr -dc 0-9)"
  [ "${free:-0}" -ge $((gb + 2)) ] || { echo "мало места на диске: нужно ${gb} ГБ и запас 2 ГБ" >&2; return 1; }
  fallocate -l "${gb}G" /swapfile || dd if=/dev/zero of=/swapfile bs=1M count=$((gb * 1024)) status=none
  chmod 0600 /swapfile
  mkswap /swapfile >/dev/null
  swapon /swapfile
  grep -qs '^/swapfile ' /etc/fstab || echo '/swapfile none swap sw 0 0' >>/etc/fstab
  echo "подкачка ${gb} ГБ включена"
}

do_restart() {
  local u failed=0
  for u in vpnpanel-xray vpnpanel-hy2 vpnpanel-awg vpnpanel-telemt nginx vpnpanel; do
    systemctl is-enabled --quiet "$u" 2>/dev/null || continue
    echo "перезапуск $u"
    systemctl restart "$u" || { echo "$u не запустился"; failed=1; }
  done
  sleep 3
  panel selftest || failed=1
  return "$failed"
}

# Используем только проверенные имена. Ошибка останавливает следующие этапы.
do_selected() {
  local selection="$1" id
  local -a ids=() mods=() pkgs=()
  local batch='^all(-xray)?(-hysteria)?(-telemt)?(-nginx)?(-certbot)?(-panel)?$'
  case "$selection" in
    xray|hysteria|telemt|nginx|certbot) ids=("$selection") ;;
    all-*)
      [[ "$selection" =~ $batch ]] || return 2
      IFS=- read -ra ids <<<"${selection#all-}" ;;
    *) return 2 ;;
  esac
  for id in "${ids[@]}"; do
    case "$id" in
      xray|hysteria|telemt) mods+=("$id") ;;
      nginx|certbot) pkgs+=("$id") ;;
    esac
  done
  if (( ${#mods[@]} )); then do_modules "${mods[@]}"; fi
  if (( ${#pkgs[@]} )); then do_system "${pkgs[@]}"; fi
  if [[ "$selection" == *-panel ]]; then do_panel; fi
}

# Тесты подключают файл ради функций.
if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  case "${1:-}" in
    check | key | modules | system | panel | restart) "do_$1" ;;
    xray | hysteria | telemt | nginx | certbot | all-*) do_selected "$1" ;;
    swap) do_swap "${2:-}" ;;
    *) echo "использование: maintain.sh check|modules|system|panel|restart" >&2; exit 2 ;;
  esac
  exit
fi

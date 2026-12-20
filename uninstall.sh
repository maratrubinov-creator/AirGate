#!/usr/bin/env bash
# Полное удаление AirGate со всеми компонентами: sudo airgate-uninstall
# (или sudo bash uninstall.sh из репозитория). Настройки, ключи, сертификаты и
# копии настроек в /root тоже удаляются.
# Остаются общие программы системы (curl, git, unzip, nftables, заголовки ядра)
# и скачанный вами репозиторий с ключом доступа к нему.
set -u

# Всё в функции: команда удаляет и саму себя.
main() {
  cd /
  [ "$(id -u)" = 0 ] || { echo "запустите через sudo / run with sudo"; exit 1; }
  [ -e /etc/vpnpanel.installed ] ||
    { echo "install.sh здесь не запускался, ничего не удаляю / nothing to remove"; exit 1; }
  echo "Будет удалено всё: панель, Xray, nginx, Hysteria, AmneziaWG, прокси Telegram,"
  echo "настройки, пользователи, ключи, сертификаты и копии настроек в /root."
  echo "Чтобы потом восстановить, сначала сохраните файл настроек из панели."
  echo "Everything will be removed, including settings, keys and the copies in /root."
  local a=""
  read -r -p "Удалить? Напишите yes / Remove? Type yes: " a
  [ "$a" = yes ] || { echo "Ничего не удалено / Nothing was removed"; exit 1; }
  export DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=l

  # Порты UDP из настроек нужны файрволу, пока панель ещё на месте.
  local hy="" awg=""
  read -r hy _ _ awg _ <<<"$(runuser -u vpnpanel -- /usr/local/bin/vpnpanel ports 2>/dev/null)" || true

  echo "== Службы"
  local u
  for u in vpnpanel-task.path vpnpanel-net vpnpanel-awg-sync.path vpnpanel-awg vpnpanel-cert.timer \
    vpnpanel-hy2-reload.path vpnpanel-hy2 vpnpanel-tg-cert.timer vpnpanel-telemt-reload.path vpnpanel-telemt \
    vpnpanel-reload.path vpnpanel vpnpanel-xray xray; do
    systemctl disable --now "$u" >/dev/null 2>&1
  done
  ip link del vpnawg 2>/dev/null
  nft delete table inet vpnpanel 2>/dev/null

  if [ -e /etc/vpnpanel.telegram ] || [ -e /etc/vpnpanel.nginx ]; then
    echo "== Прокси Telegram и nginx"
    systemctl disable --now nginx >/dev/null 2>&1
    systemctl unmask nginx >/dev/null 2>&1
    apt-get purge -y -qq nginx nginx-common libnginx-mod-stream
    rm -rf /etc/nginx /var/log/nginx
  fi

  if dpkg -s amneziawg >/dev/null 2>&1 || dpkg -s amneziawg-tools >/dev/null 2>&1; then
    echo "== AmneziaWG"
    modprobe -r amneziawg 2>/dev/null
    # Только установленные: незнакомое имя сорвало бы удаление остальных.
    local pk=()
    for u in amneziawg amneziawg-dkms amneziawg-tools; do dpkg -s "$u" >/dev/null 2>&1 && pk+=("$u"); done
    apt-get purge -y -qq "${pk[@]}"
  fi
  rm -f /etc/apt/sources.list.d/amnezia-ubuntu-ppa-* /etc/apt/trusted.gpg.d/amnezia-ubuntu-ppa*

  if [ -e /etc/vpnpanel.certbot ]; then
    echo "== certbot"
    apt-get purge -y -qq certbot
    rm -rf /etc/letsencrypt /var/lib/letsencrypt /var/log/letsencrypt
  fi
  rm -f /etc/letsencrypt/renewal-hooks/deploy/vpnpanel
  rm -rf /var/www/vpnpanel-acme

  echo "== qrencode и, на старых установках, caddy"
  # caddy стоял до версии 0.72: убираются и его настройки с сертификатами.
  apt-get purge -y -qq qrencode
  apt-get purge -y -qq caddy

  if command -v ufw >/dev/null && ufw status | grep -q "^Status: active"; then
    echo "== Правила файрвола"
    local p
    for p in 80/tcp 443/tcp 443/udp ${hy:+"$hy/udp"} ${awg:+"$awg/udp"}; do
      ufw delete allow "$p" >/dev/null 2>&1
    done
    ufw route delete allow in on vpnawg >/dev/null 2>&1
  fi

  echo "== Файлы и пользователи"
  rm -rf /etc/systemd/system/vpnpanel* /etc/systemd/system/xray.service* /etc/systemd/system/xray@.service*
  rm -f /usr/local/sbin/vpnpanel-* /usr/local/bin/vpnpanel /usr/local/bin/xray /usr/local/bin/hysteria /usr/local/bin/telemt
  rm -rf /usr/local/share/xray /usr/local/etc/xray /var/log/xray
  rm -rf /usr/local/lib/vpnpanel /usr/local/share/vpnpanel /var/lib/vpnpanel /var/lib/vpnpanel-task \
    /var/lib/vpnpanel-cert /var/lib/vpnpanel-src /var/lib/vpnpanel-telemt /var/lib/private/vpnpanel-telemt \
    /var/log/vpnpanel /var/www/vpnpanel-site /var/www/vpnpanel-sites /etc/caddy /var/lib/caddy
  rm -f /etc/logrotate.d/vpnpanel /etc/systemd/system/nginx.service.d/vpnpanel.conf
  rmdir /etc/systemd/system/nginx.service.d 2>/dev/null
  rm -rf /etc/vpnpanel-deploy /etc/vpnpanel-tg /etc/sysctl.d/90-vpnpanel.conf /etc/sysctl.d/91-vpnpanel-awg.conf
  rm -f /run/vpnpanel-awg.*
  rm -rf /root/vpnpanel-backup-* /root/vpnpanel-web-* /root/vpnpanel-sites-*
  for u in vpnpanel-telemt vpnpanel-xray vpnpanel; do userdel "$u" 2>/dev/null; done
  # Служебный пользователь, оставленный установщиком Xray; обычных не трогаем.
  if [ "$(id -u xray 2>/dev/null || echo 1000)" -lt 1000 ]; then userdel xray 2>/dev/null; fi
  systemctl daemon-reload

  # Пакеты могли не удалиться, например если apt был занят. Тогда отметки об
  # установке остаются, и команду можно запустить ещё раз.
  local left=() ours="caddy amneziawg qrencode"
  if [ -e /etc/vpnpanel.telegram ] || [ -e /etc/vpnpanel.nginx ]; then ours="$ours nginx"; fi
  if [ -e /etc/vpnpanel.certbot ]; then ours="$ours certbot"; fi
  for u in $ours; do
    if dpkg -s "$u" 2>/dev/null | grep -q "^Status: install ok installed"; then left+=("$u"); fi
  done
  if [ "${#left[@]}" -gt 0 ]; then
    echo "Не удалились пакеты / packages left: ${left[*]}"
    echo "Повторите позже / run again later: sudo airgate-uninstall"
    exit 1
  fi
  rm -f /etc/vpnpanel.installed /etc/vpnpanel.site.sha256 /etc/vpnpanel.telegram /etc/vpnpanel.web /etc/vpnpanel.nginx /etc/vpnpanel.certbot /usr/local/sbin/airgate-uninstall
  echo "Удалено / Removed."
}
main; exit

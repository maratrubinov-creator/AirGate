#!/usr/bin/env bash
# Удаляет всё, что поставил install.sh. Настройки и ключи тоже удаляются.
set -u
[ "$(id -u)" = 0 ] || { echo "запустите через sudo"; exit 1; }
[ -e /etc/vpnpanel.installed ] || { echo "install.sh здесь не запускался, ничего не удаляю"; exit 1; }
read -r -p "Удалить панель, Xray, Caddy и все настройки? / Remove the panel, Xray, Caddy and all settings? yes: " a
[ "$a" = yes ] || exit 1
systemctl disable --now vpnpanel-cert.timer vpnpanel-hy2-reload.path vpnpanel-hy2 vpnpanel-reload.path vpnpanel vpnpanel-xray 2>/dev/null
rm -f /etc/systemd/system/vpnpanel*.service /etc/systemd/system/vpnpanel-reload.path /etc/systemd/system/vpnpanel-cert.timer /etc/systemd/system/vpnpanel-hy2-reload.path
rm -f /usr/local/bin/hysteria /usr/local/sbin/vpnpanel-hy2-reload
rm -rf /var/lib/vpnpanel-cert /usr/local/sbin/vpnpanel-cert /etc/sysctl.d/90-vpnpanel.conf
rm -f /usr/local/sbin/vpnpanel-reload /usr/local/bin/vpnpanel
if [ -e /etc/vpnpanel.telegram ]; then
  systemctl disable --now nginx vpnpanel-tg-cert.timer vpnpanel-telemt-reload.path vpnpanel-telemt 2>/dev/null
  rm -rf /etc/vpnpanel-tg /usr/local/sbin/vpnpanel-tg-cert /etc/systemd/system/vpnpanel-tg-cert.timer
  rm -f /etc/systemd/system/vpnpanel-telemt-reload.path /usr/local/sbin/vpnpanel-telemt-reload /usr/local/bin/telemt
  DEBIAN_FRONTEND=noninteractive apt-get purge -y -qq nginx nginx-common libnginx-mod-stream
  rm -rf /etc/nginx /var/lib/vpnpanel-telemt /var/lib/private/vpnpanel-telemt /etc/vpnpanel.telegram
  userdel vpnpanel-telemt 2>/dev/null
fi
systemctl disable --now vpnpanel-task.path vpnpanel-net vpnpanel-awg-sync.path vpnpanel-awg 2>/dev/null
rm -f /etc/systemd/system/vpnpanel-awg-sync.path /etc/systemd/system/vpnpanel-awg-sync.service /etc/systemd/system/vpnpanel-awg.service
rm -f /usr/local/sbin/vpnpanel-awg-* /etc/sysctl.d/91-vpnpanel-awg.conf /run/vpnpanel-awg.*
nft delete table inet vpnpanel 2>/dev/null
rm -f /etc/systemd/system/vpnpanel-task.path /etc/systemd/system/vpnpanel-task.service /etc/systemd/system/vpnpanel-net.service
rm -f /usr/local/sbin/vpnpanel-task /usr/local/sbin/vpnpanel-net
rm -rf /usr/local/lib/vpnpanel /var/lib/vpnpanel-task /etc/systemd/system/vpnpanel.service.d
rm -rf /etc/vpnpanel-deploy /var/lib/vpnpanel-src # ключ репозитория и скачанная копия
systemctl daemon-reload
if [ -x /usr/local/bin/xray ]; then
  t="$(mktemp)"
  curl -fsSL -o "$t" https://github.com/XTLS/Xray-install/raw/main/install-release.sh && bash "$t" remove --purge
  rm -f "$t"
fi
DEBIAN_FRONTEND=noninteractive apt-get purge -y -qq caddy
rm -rf /var/lib/vpnpanel /var/log/vpnpanel /var/www/vpnpanel-site /var/www/vpnpanel-sites /usr/local/share/vpnpanel /etc/caddy
userdel vpnpanel 2>/dev/null
userdel vpnpanel-xray 2>/dev/null
rm -f /etc/vpnpanel.installed /etc/vpnpanel.site.sha256
echo "Удалено."

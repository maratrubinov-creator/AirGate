# Общие функции install.sh и update.sh.
SITE=/var/www/vpnpanel-site
SITE_SUM=/etc/vpnpanel.site.sha256
SITES=/var/www/vpnpanel-sites # свои сайты для дополнительных имён: папка по имени
READY=/usr/local/share/vpnpanel

# Установщик Xray запускается от root, поэтому берётся один проверенный коммит
# XTLS/Xray-install и сверяется его контрольная сумма. Менять их только вместе.
XRAY_INSTALL_COMMIT=9d3ad49a3294d4c1d042f1fb6a16360b4d1befd1
XRAY_INSTALL_SHA256=91fd40e9b6f222b5819f3ba91f0bfb4bb8c4d425a7c0ffe9d8b155d25ed79609
fetch_xray_installer() { # куда-сохранить
  curl -fsSL --retry 8 --retry-delay 3 --retry-all-errors --connect-timeout 15 \
    -o "$1" "https://github.com/XTLS/Xray-install/raw/$XRAY_INSTALL_COMMIT/install-release.sh" || return 1
  echo "$XRAY_INSTALL_SHA256  $1" | sha256sum --quiet -c -
}

# Сообщения на выбранном при установке языке: UI_LANG=en, иначе русский.
t() { if [ "${UI_LANG:-ru}" = en ]; then printf '%s' "$2"; else printf '%s' "$1"; fi; }

# Домены спрашиваются во время установки.
clean_domain() { # ответ человека -> имя без https://, косой черты и заглавных букв
  local d="${1,,}"
  d="${d#http://}"
  d="${d#https://}"
  echo "${d%/}"
}
resolve() { getent ahostsv4 "$1" 2>/dev/null | awk '{print $1; exit}'; }
domain_problem() { # имя нужный-адрес-или-пусто занятые-имена... -> причина отказа или ничего
  local d="$1" ip="$2" got o
  shift 2
  [[ "$d" =~ ^[a-z0-9.-]+\.[a-z0-9-]+$ ]] || { echo "$(t "это не похоже на домен (пример: vpn.example.com)" "this does not look like a domain (example: vpn.example.com)")"; return 0; }
  for o; do [ "$d" != "$o" ] || { echo "$(t "нужны разные имена" "the names must be different")"; return 0; }; done
  got="$(resolve "$d")" || true
  [ -n "$got" ] || { echo "$(t "домен $d не найден в DNS (проверьте A-запись)" "$d is not found in DNS (check the A record)")"; return 0; }
  [ -z "$ip" ] || [ "$got" = "$ip" ] || echo "$(t "домен $d указывает на $got, а нужен $ip (без проксирования Cloudflare)" "$d points to $got instead of $ip (no Cloudflare proxying)")"
}
ask_domain() { # переменная вопрос нужный-адрес можно-пропустить занятые-имена...
  local var="$1" question="$2" ip="$3" optional="$4" answer why
  shift 4
  while :; do
    read -r -p "$question: " answer || return 1
    answer="$(clean_domain "$answer")"
    if [ -z "$answer" ]; then
      [ -z "$optional" ] || break
      continue
    fi
    why="$(domain_problem "$answer" "$ip" "$@")"
    [ -n "$why" ] || break
    echo "  $why"
  done
  printf -v "$var" %s "$answer"
}

# Кладёт на сервер готовые сайты и скрипт, который раскладывает их по доменам.
ask_yes() { # переменная вопрос ответ-по-умолчанию(yes|no); заданное заранее не спрашивается
  local var="$1" question="$2" def="$3" answer hint
  if [ -n "${!var:-}" ]; then return 0; fi
  if [ ! -t 0 ] && [ -z "${ASK_PIPE:-}" ]; then printf -v "$var" '%s' "$def"; return 0; fi
  if [ "$def" = yes ]; then hint="Y/n"; else hint="y/N"; fi
  while :; do
    read -r -p "$question [$hint]: " answer || answer=""
    answer="${answer//[[:space:]]/}"
    case "${answer,,}" in
      "") printf -v "$var" '%s' "$def"; return 0 ;;
      y | yes) printf -v "$var" yes; return 0 ;;
      n | no) printf -v "$var" no; return 0 ;;
    esac
    t "Не понял ответ. Введите yes или no (y или n)." "Please answer yes or no (y or n)."; echo
  done
}

# Итог установки: сначала адрес, затем пароль. Если всё удалось, экран
# очищается вместе с прокруткой и остаётся только он. Если что-то не вышло,
# журнал не стирается: по нему ищут причину.
# Установка оборвалась после создания настроек: пароль больше нигде не появится.
show_unfinished() { # вывод panel init
  case "$1" in *"Пароль: "* | *"Password: "*) ;; *) return 0 ;; esac
  echo
  echo "$(t "Настройки панели уже созданы. Сохраните (пароль больше не покажется) и никому не присылайте:" "The panel settings are made. Save these (the password is not shown again) and do not send them to anyone:")"
  printf '%s\n' "$1"
}

final_screen() { # адрес пароль(пусто: прежний) — состояния и WARN берутся готовыми
  local blue="" bold="" green="" off="" line="- - - - - - - - - - - - - - - - - - - - - - - -"
  if [ -t 1 ] || [ -n "${TTY_OUT:-}" ]; then
    blue=$'\e[1;34m' bold=$'\e[1m' green=$'\e[1;32m' off=$'\e[0m'
    # clear стирает и прокрутку; запасной вариант на случай незнакомого терминала.
    if [ "${#WARN[@]}" = 0 ]; then clear 2>/dev/null || printf '\033[H\033[2J\033[3J'; fi
  fi
  echo
  echo "$green$(t "AirGate установлен" "AirGate is installed")$off"
  echo "$line"
  echo
  echo "$(t "Адрес панели:" "Panel address:") $blue$1$off"
  echo
  echo "$(t "Пароль:" "Password:") $bold${2:-$(t "прежний, из файла настроек" "unchanged, from the settings file")}$off"
  echo
  echo "$line"
  echo "Hysteria 2: $HY2_STATE"
  echo "AmneziaWG: $AWG_STATE"
  echo "$(t "Прокси Telegram" "Telegram proxy"): $TG_STATE"
  echo "$line"
  if [ "${#WARN[@]}" -gt 0 ]; then
    printf '%s\n' "${WARN[@]}"
    echo "$line"
  fi
  echo "$bold$(t "Сохраните этот экран!" "Please save this screen!")$off"
  echo
  echo "$(t "Новый пароль, если потеряете:" "If you lose the password:")"
  echo "  sudo -u vpnpanel vpnpanel passwd && sudo systemctl restart vpnpanel"
  echo "$(t "Удалить всё:" "Remove everything:") sudo airgate-uninstall"
}

# Скачивание, за которым видно: в терминале одна обновляющаяся строка, в панели
# строки журнала.
fetch_show() { # адрес файл название
  local size got pid line last=""
  size="$(curl -fsSLI --connect-timeout 15 "$1" 2>/dev/null | tr -d '\r' | awk 'tolower($1)=="content-length:" {n=$2} END {print n+0}')" || size=0
  curl -fsSL --retry 8 --retry-delay 3 --retry-all-errors --connect-timeout 15 -o "$2" "$1" &
  pid=$!
  local alive=1
  while [ "$alive" = 1 ]; do
    # Сначала проверка, потом размер: последняя строка показывает весь файл.
    kill -0 "$pid" 2>/dev/null || alive=0
    got="$(stat -c %s "$2" 2>/dev/null)" || got=0
    line="$(awk -v g="$got" -v s="$size" -v n="$3" -v of="$(t "из" "of")" -v mb="$(t "МБ" "MB")" 'BEGIN {
      if (s > 0) printf "%s: %.1f %s %.1f %s (%d %%)", n, g / 1048576, of, s / 1048576, mb, (g < s ? g * 100 / s : 100)
      else printf "%s: %.1f %s", n, g / 1048576, mb }')"
    if [ "$line" != "$last" ]; then
      if [ -t 1 ]; then printf '\r%s' "$line"; else echo "$line"; fi
      last="$line"
    fi
    if [ "$alive" = 1 ]; then sleep 1; fi
  done
  if [ -t 1 ]; then echo; fi
  wait "$pid"
}

install_ready() { # откуда
  rm -rf "$READY"
  install -d -m 0755 "$READY"
  cp -r "$1/ready" "$1/lib.sh" "$1/sites.sh" "$READY/"
  chmod -R u=rwX,go=rX "$READY"
}

# Ставит сайт из репозитория. Если вы меняли файлы сайта, он не трогается.
install_site() {
  if [ -f "$SITE/index.html" ] && ! grep -q "A small personal page" "$SITE/index.html"; then
    if [ ! -f "$SITE_SUM" ] || ! (cd "$SITE" && sha256sum --quiet -c "$SITE_SUM" >/dev/null 2>&1); then
      echo "$(t "Сайт изменён вами, оставляю как есть." "You have changed the website, leaving it as it is.")"
      return 0
    fi
  fi
  rm -rf "$SITE"
  install -d -m 0755 "$SITE"
  cp -r "$1/site/." "$SITE/"
  chmod -R u=rwX,go=rX "$SITE"
  if id vpnpanel >/dev/null 2>&1; then chown -R vpnpanel:vpnpanel "$SITE"; fi
  (cd "$SITE" && find . -type f -print0 | sort -z | xargs -0 sha256sum) >"$SITE_SUM"
}

# Веб-сервер: Nginx, сертификаты выпускает certbot.
NGINX_MARK=${NGINX_MARK:-/etc/vpnpanel.nginx}
CERTBOT_MARK=${CERTBOT_MARK:-/etc/vpnpanel.certbot}
ACME=${ACME:-/var/www/vpnpanel-acme}
LE=${LE:-/etc/letsencrypt/live}

reserve_path() { runuser -u vpnpanel -- /usr/local/bin/vpnpanel reserve 2>/dev/null || true; }

# Всё содержимое nginx.conf: сайт с панелью и прокси Telegram (если задан домен).
# Пятый аргумент: yes всё; acme только порт 80, пока сертификатов ещё нет; пусто без сайта.
nginx_conf() { # домен секретный-путь web-proxy-домен fake-tls-домен yes|acme|пусто
  local domain="$1" path="$2" web="$3" tls="$4" site="$5" v6="" reserve d root
  if grep -q . /proc/net/if_inet6 2>/dev/null; then v6=1; fi
  cat <<NGINX
# Создаётся панелью, правки будут перезаписаны.
user www-data;
worker_processes auto;
worker_rlimit_nofile 65536;
pid /run/nginx.pid;
error_log /var/log/nginx/error.log crit;
include /etc/nginx/modules-enabled/*.conf;

events {
	worker_connections 16384;
}
NGINX
  if [ -n "$web" ]; then
    cat <<NGINX

# Порт 443 разводится по имени сервера (SNI).
# Настоящий адрес клиента передаётся дальше заголовком PROXY protocol.
stream {
	# Без адресов клиентов: только имя, куда ушло, объём и длительность.
	log_format sni '\$time_iso8601 \$ssl_preread_server_name \$upstream_addr in=\$bytes_received out=\$bytes_sent t=\$session_time st=\$status';
	map \$ssl_preread_server_name \$backend {
		$web 127.0.0.1:7444;
${tls:+		$tls 127.0.0.1:8445;}
		default 127.0.0.1:8446;
	}
	server {
		listen 443;
${v6:+		listen [::]:443;}
		ssl_preread on;
		proxy_protocol on;
		proxy_pass \$backend;
		proxy_connect_timeout 10s;
		proxy_timeout 1h;
		access_log /var/log/nginx/stream.log sni;
	}
}
NGINX
  fi
  cat <<NGINX

http {
	server_tokens off;
NGINX
  if [ -n "$web" ]; then
    cat <<NGINX
	# Telegram web proxy: HTTPS кончается здесь, дальше запросы идут в telemt.
	upstream telemt_web {
		server 127.0.0.1:18080;
		keepalive 32;
	}
	server {
		listen 127.0.0.1:7444 ssl http2 proxy_protocol;
		server_name $web;
		set_real_ip_from 127.0.0.1;
		real_ip_header proxy_protocol;
		access_log off;
		ssl_certificate /etc/vpnpanel-tg/cert.pem;
		ssl_certificate_key /etc/vpnpanel-tg/key.pem;
		ssl_protocols TLSv1.2 TLSv1.3;
		client_max_body_size 2m;
		location / {
			proxy_pass http://telemt_web;
			proxy_http_version 1.1;
			proxy_set_header Host \$host;
			proxy_set_header X-Forwarded-For \$remote_addr;
			proxy_set_header Connection "";
			proxy_read_timeout 90s;
			proxy_send_timeout 90s;
			proxy_request_buffering off;
			proxy_buffering off;
			proxy_next_upstream off;
		}
	}
NGINX
  fi
  if [ "$site" = acme ]; then
    cat <<NGINX
	server {
		listen 80 default_server;
${v6:+		listen [::]:80 default_server;}
		location /.well-known/acme-challenge/ {
			root $ACME;
		}
		location / {
			return 404;
		}
	}
NGINX
  fi
  if [ "$site" = yes ]; then
    reserve="$(reserve_path)"
    cat <<NGINX
	include /etc/nginx/mime.types;
	default_type application/octet-stream;
	charset utf-8;
	sendfile on;
	access_log off;
	absolute_redirect off;
	gzip on;
	gzip_proxied any;
	gzip_types text/plain text/css text/xml application/xml application/javascript text/javascript application/json image/svg+xml;
	keepalive_requests 100000;
	large_client_header_buffers 4 32k;
	ssl_protocols TLSv1.2 TLSv1.3;
	ssl_session_cache shared:web:10m;

	# Порт 80: подтверждение имён для certbot и перевод на HTTPS.
	server {
		listen 80 default_server;
${v6:+		listen [::]:80 default_server;}
		location /.well-known/acme-challenge/ {
			root $ACME;
		}
		location / {
			return 404;
		}
	}
	server {
		listen 80;
${v6:+		listen [::]:80;}
		server_name $domain${web:+ $web}${tls:+ $tls};
		location /.well-known/acme-challenge/ {
			root $ACME;
		}
		location / {
			return 308 https://\$host\$request_uri;
		}
	}

	# Чужим именам сертификат не показывается.
	server {
		listen 127.0.0.1:8444 ssl http2 default_server;
		listen 127.0.0.1:8447 ssl http2 proxy_protocol default_server;
		ssl_reject_handshake on;
	}
	server {
		# 8447: сюда Xray отдаёт посетителей без ключа вместе с их адресом
		# (PROXY protocol). 8444: проверки на самом сервере и прокси Telegram.
		listen 127.0.0.1:8444 ssl http2;
		listen 127.0.0.1:8447 ssl http2 proxy_protocol;
		set_real_ip_from 127.0.0.1;
		real_ip_header proxy_protocol;
		server_name $domain;
		ssl_certificate $LE/$domain/fullchain.pem;
		ssl_certificate_key $LE/$domain/privkey.pem;
		root $SITE;
		index index.html;
		add_header Strict-Transport-Security "max-age=31536000" always;
		# Сайт нельзя превратить в service worker, который перехватил бы запросы панели.
		if (\$http_service_worker) {
			return 404;
		}
		error_page 403 =404 /404.html;
		error_page 404 /404.html;
		# Сайт на одном адресе с панелью, поэтому скрипты на нём не выполняются.
		location / {
			add_header Strict-Transport-Security "max-age=31536000" always;
			add_header Content-Security-Policy "script-src 'none'; object-src 'none'; base-uri 'self'" always;
		}
NGINX
    # Резервный профиль XHTTP поверх обычного TLS: свой секретный путь.
    if [[ "$reserve" =~ ^[0-9a-f]+$ ]]; then
      cat <<NGINX
		location /$reserve/ {
			grpc_pass grpc://127.0.0.1:2098;
			grpc_set_header Host \$host;
			grpc_set_header X-Forwarded-For \$remote_addr;
			grpc_set_header X-Reserve 1;
			grpc_read_timeout 1h;
			grpc_send_timeout 1h;
			client_body_timeout 1h;
			client_max_body_size 0;
			gzip off;
		}
NGINX
    fi
    # Без этого nginx перенаправил бы /s на /s/ и выдал бы скрытый раздел.
    printf '\t\tlocation = /s {\n\t\t\treturn 404;\n\t\t}\n'
    for d in "$path" s; do
      cat <<NGINX
		location /$d/ {
			proxy_pass http://127.0.0.1:2096;
			proxy_http_version 1.1;
			proxy_set_header Host \$host;
			proxy_set_header X-Forwarded-For \$remote_addr;
			proxy_set_header X-Forwarded-Proto https;
			client_max_body_size 25m;
			proxy_read_timeout 120s;
		}
NGINX
    done
    echo '	}'
    # Дополнительные имена прокси Telegram со своими сайтами.
    for d in "$web" "$tls"; do
      [ -n "$d" ] || continue
      root="$SITE"
      if [ -f "$SITES/$d/index.html" ]; then root="$SITES/$d"; fi
      cat <<NGINX
	server {
		listen 127.0.0.1:8444 ssl http2;
		server_name $d;
		ssl_certificate $LE/$d/fullchain.pem;
		ssl_certificate_key $LE/$d/privkey.pem;
		root $root;
		index index.html;
		error_page 403 =404 /404.html;
		error_page 404 /404.html;
	}
NGINX
    done
  fi
  echo '}'
}

write_nginx() { # те же аргументы, что у nginx_conf
  local tmp
  tmp="$(mktemp)"
  nginx_conf "$@" >"$tmp"
  nginx -t -q -c "$tmp"
  install -m 0644 "$tmp" /etc/nginx/nginx.conf
  rm -f "$tmp"
}

ensure_nginx() {
  if command -v nginx >/dev/null; then
    [ -e "$NGINX_MARK" ] || [ -e /etc/vpnpanel.telegram ] ||
      { echo "$(t "nginx уже установлен не панелью" "nginx was installed by something else")" >&2; return 1; }
  else
    touch "$NGINX_MARK"
    # Не даём пакету запуститься: порты заняты.
    systemctl mask nginx >/dev/null 2>&1
    apt-get update -qq
    DEBIAN_FRONTEND=noninteractive apt-get -o Dpkg::Use-Pty=0 install -y -qq nginx libnginx-mod-stream >/dev/null
    systemctl unmask nginx >/dev/null 2>&1
    systemctl disable --now nginx >/dev/null 2>&1 || true
  fi
  touch "$NGINX_MARK"
}

ensure_certbot() {
  if ! command -v certbot >/dev/null; then
    touch "$CERTBOT_MARK"
    apt-get update -qq
    DEBIAN_FRONTEND=noninteractive apt-get -o Dpkg::Use-Pty=0 install -y -qq certbot >/dev/null
  fi
  install -d -m 0755 "$ACME" /etc/letsencrypt/renewal-hooks/deploy
  cat >/etc/letsencrypt/renewal-hooks/deploy/vpnpanel <<'SH'
#!/bin/sh
# После продления раздаёт свежий сертификат Nginx, Hysteria и прокси Telegram.
if systemctl is-active --quiet nginx; then systemctl reload nginx; fi
for u in vpnpanel-cert vpnpanel-tg-cert; do
  if systemctl is-enabled --quiet "$u.timer" 2>/dev/null; then systemctl start "$u.service"; fi
done
SH
  chmod 0755 /etc/letsencrypt/renewal-hooks/deploy/vpnpanel
}

# Сертификат certbot. Проверка имени идёт через порт 80 работающего веб-сервера.
web_cert() { # домен
  certbot certonly --webroot -w "$ACME" -d "$1" --cert-name "$1" -n --agree-tos \
    --register-unsafely-without-email --keep-until-expiring -q
}

# Получает недостающие сертификаты и записывает настройки. Порт 80 уже должен
# обслуживать подтверждение имён.
write_web() { # домен секретный-путь [web-proxy-домен fake-tls-домен]
  local d
  for d in "$1" "${3:-}" "${4:-}"; do
    if [ -n "$d" ]; then web_cert "$d"; fi
  done
  write_nginx "$1" "$2" "${3:-}" "${4:-}" yes
}

restart_web() { systemctl restart nginx; }

# Опасный участок: ошибка, Ctrl-C и остановка службы возвращают как было.
# Обрыв связи работу не прерывает: она идёт до конца, вывод остаётся в журнале.
guard() { # функция-отката файл-журнала
  trap "$1" ERR INT TERM
  trap '' HUP PIPE
  exec > >(trap '' INT TERM; exec tee -a "$2") 2>&1
}
unguard() { trap - ERR INT TERM; }

# У службы nginx из Ubuntu нет перезапуска после сбоя, а без него не открыть
# ни панель, ни сайт, и не работает VLESS.
keep_nginx_running() { # где лежат настройки служб
  local dir="${1:-/etc/systemd/system}/nginx.service.d"
  install -d -m 0755 "$dir"
  printf '[Unit]\nStartLimitIntervalSec=0\n\n[Service]\nRestart=on-failure\nRestartSec=5\n' >"$dir/vpnpanel.conf"
  chmod 0644 "$dir/vpnpanel.conf"
  systemctl daemon-reload
}

# Код ответа по имени: запрос идёт тем же путём, что и снаружи.
web_code() { curl -s -m 10 -o /dev/null -w '%{http_code}' --resolve "$1:443:127.0.0.1" --resolve "$1:80:127.0.0.1" "$2" || true; }
web_expect() { # имя адрес код что
  local got="" _
  for _ in $(seq 30); do
    got="$(web_code "$1" "$2")"
    [ "$got" != "$3" ] || { echo "  $4: $got"; return 0; }
    sleep 2
  done
  echo "  $4: $(t "ответ $got вместо $3" "got $got instead of $3")"
  return 1
}
# Сайты всех имён, страница 404, переход с HTTP и панель. Адрес панели не печатается.
check_web() { # домен секретный-путь [web-proxy-домен fake-tls-домен]
  local d
  for d in "$1" "${3:-}" "${4:-}"; do
    [ -z "$d" ] || web_expect "$d" "https://$d/" 200 "$(t "сайт $d" "site $d")" || return 1
  done
  web_expect "$1" "https://$1/no-such-page-$RANDOM" 404 "$(t "страница 404" "404 page")" || return 1
  web_expect "$1" "http://$1/" 308 "$(t "переход с HTTP" "HTTP redirect")" || return 1
  web_expect "$1" "https://$1/$2/" 200 "$(t "панель" "panel")"
}

# Начало скриптов, копирующих сертификат: где он лежит.
cert_source() {
  cat <<'SH'
crt="/etc/letsencrypt/live/$domain/fullchain.pem"
key="/etc/letsencrypt/live/$domain/privkey.pem"
[ -f "$crt" ] || { echo "сертификат для $domain не найден" >&2; exit 1; }
SH
}

write_hy2_cert_script() {
  {
    cat <<'SH'
#!/bin/sh
# Копирует свежий сертификат веб-сервера и перезапускает Hysteria, только если он изменился.
set -eu
domain="$1"
out=/var/lib/vpnpanel-cert
SH
    cert_source
    cat <<'SH'
install -d -m 0750 -o root -g vpnpanel "$out"
if cmp -s "$crt" "$out/cert.pem"; then exit 0; fi
install -m 0640 -o root -g vpnpanel "$key" "$out/key.pem"
install -m 0640 -o root -g vpnpanel "$crt" "$out/cert.pem"
systemctl try-restart vpnpanel-hy2
SH
  } >/usr/local/sbin/vpnpanel-cert
  chmod 0755 /usr/local/sbin/vpnpanel-cert
}

write_tg_cert_script() {
  {
    cat <<'SH'
#!/bin/sh
# Копирует сертификат web proxy для nginx и перечитывает nginx, если он изменился.
set -eu
domain="$1"
out=/etc/vpnpanel-tg
SH
    cert_source
    cat <<'SH'
install -d -m 0700 "$out"
if cmp -s "$crt" "$out/cert.pem"; then exit 0; fi
install -m 0600 "$key" "$out/key.pem"
install -m 0600 "$crt" "$out/cert.pem"
if systemctl is-active --quiet nginx; then systemctl reload nginx; fi
SH
  } >/usr/local/sbin/vpnpanel-tg-cert
  chmod 0755 /usr/local/sbin/vpnpanel-tg-cert
}

# Возвращает настройки из копии. Каталог принадлежит панели, поэтому подложенная
# в нём ссылка удаляется, а не открывается с правами root.
restore_data() { # копия каталог
  cp -a --remove-destination "$1/data.json" "$1/xray.json" "$2/"
}

# Оставляет три последние копии прежних версий: в них секретные ключи.
# Удаляются только папки с именем из даты и времени.
# Всё, что обновление переписывает в системе: службы, помощники, их скрипты и
# Hysteria. Копия нужна, чтобы откат вернул и их.
save_system() { # куда-сохранить [корень]
  local root="${2:-}" f
  for f in "$root"/etc/systemd/system/vpnpanel* "$root"/usr/local/sbin/vpnpanel-* \
    "$root/usr/local/sbin/airgate-uninstall" "$root/usr/local/lib/vpnpanel" "$root/usr/local/bin/hysteria"; do
    if [ -e "$f" ]; then printf '%s\n' "${f#"$root"/}"; fi
  done | tar -C "${root:-/}" -cf "$1/system.tar" -T -
}
restore_system() { # откуда [корень]
  if [ -f "$1/system.tar" ]; then tar -C "${2:-/}" --recursive-unlink -xf "$1/system.tar"; fi
}

prune_backups() { # где лежат
  local kind
  # Отдельно по видам: обновления, прежние смены веб-сервера, смены сайтов.
  for kind in backup web sites; do
    find "${1:-/root}" -mindepth 1 -maxdepth 1 -type d \
      -regex ".*/vpnpanel-$kind-[0-9]+-[0-9]+" | sort -r | tail -n +4 |
      while IFS= read -r old; do rm -rf -- "$old"; done
  done
}

# Чужую программу даже о версии спрашиваем не от root.
unpriv() { if [ "$(id -u)" = 0 ]; then runuser -u nobody -- "$@"; else "$@"; fi; }

# Версия не ниже нужной: обновлённое из панели назад не откатывается.
at_least() { [ "$(printf '%s\n%s\n' "${1#v}" "${2#v}" | sort -V | head -n 1)" = "${2#v}" ]; }

# Hysteria 2: официальный сервер, копия сертификата, службы, буферы UDP.
HY2_VERSION=v2.14.0
# Сумма этого выпуска: подменённый позже файл не пройдёт. Менять вместе с версией.
HY2_SHA256=fc25edff9948708cb00a4ff01f3bccde677660aca050133bb1ad46c6860362d2

install_hysteria_binary() { # папка репозитория
  local have
  have="$(unpriv /usr/local/bin/hysteria version 2>/dev/null | awk '$1=="Version:" {print $2}')" || true
  if [ -n "$have" ] && at_least "$have" "$HY2_VERSION"; then return 0; fi
  if [ -f "$1/hysteria-linux-amd64" ]; then
    if echo "$HY2_SHA256  $1/hysteria-linux-amd64" | sha256sum --quiet -c - 2>/dev/null; then
      echo "$(t "Ставлю Hysteria из файла рядом со скриптом" "Installing Hysteria from the file next to the script")"
      install -m 0755 "$1/hysteria-linux-amd64" /usr/local/bin/hysteria
      return 0
    fi
    echo "$(t "Файл Hysteria рядом со скриптом не совпал с ожидаемой суммой, скачиваю заново" "The Hysteria file next to the script does not match the expected sum, downloading it again")"
  fi
  local tmp url want
  tmp="$(mktemp -d)"
  url="https://github.com/HyNetworks/hysteria/releases/download/app%2F$HY2_VERSION"
  echo "== $(t "Скачиваю Hysteria $HY2_VERSION" "Downloading Hysteria $HY2_VERSION")"
  fetch_show "$url/hysteria-linux-amd64" "$tmp/hysteria-linux-amd64" Hysteria
  curl -fsSL --retry 8 --retry-delay 3 --retry-all-errors --connect-timeout 15 -o "$tmp/hashes.txt" "$url/hashes.txt"
  echo "== $(t "Проверяю контрольную сумму и ставлю" "Checking the checksum and installing")"
  want="$(awk '$2 ~ /(^|\/)hysteria-linux-amd64$/ {print $1}' "$tmp/hashes.txt")"
  [ -n "$want" ]
  echo "$want  $tmp/hysteria-linux-amd64" | sha256sum --quiet -c -
  echo "$HY2_SHA256  $tmp/hysteria-linux-amd64" | sha256sum --quiet -c -
  install -m 0755 "$tmp/hysteria-linux-amd64" /usr/local/bin/hysteria
  rm -rf "$tmp"
}

setup_hysteria() { # домен папка-репозитория
  install_hysteria_binary "$2"
  echo "== $(t "Настраиваю службу и сертификат" "Setting up the service and the certificate")"

  cat >/etc/systemd/system/vpnpanel-hy2.service <<'UNIT'
[Unit]
Description=Hysteria 2 for VPN panel
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=0

[Service]
User=vpnpanel-xray
SupplementaryGroups=vpnpanel
Environment=HYSTERIA_DISABLE_UPDATE_CHECK=1
# Первая строка "# off" означает, что Hysteria выключена в панели.
ExecCondition=/bin/sh -c '! grep -qx "# off" /var/lib/vpnpanel/hy2.yaml'
ExecStart=/usr/local/bin/hysteria server -c /var/lib/vpnpanel/hy2.yaml
Restart=on-failure
RestartSec=2
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
UNIT

  cat >/usr/local/sbin/vpnpanel-hy2-reload <<'SH'
#!/bin/sh
# Повторяет перезапуск, если настройки снова изменились во время него.
f=/var/lib/vpnpanel/hy2.yaml
while :; do
  a=$(sha256sum "$f")
  systemctl restart vpnpanel-hy2 || exit 1
  [ "$a" = "$(sha256sum "$f")" ] && break
done
SH
  cat >/etc/systemd/system/vpnpanel-hy2-reload.service <<'UNIT'
[Unit]
Description=Restart Hysteria after config change
StartLimitIntervalSec=0

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/vpnpanel-hy2-reload
UNIT
  cat >/etc/systemd/system/vpnpanel-hy2-reload.path <<'UNIT'
[Unit]
Description=Watch Hysteria config

[Path]
PathChanged=/var/lib/vpnpanel/hy2.yaml

[Install]
WantedBy=multi-user.target
UNIT

  write_hy2_cert_script
  chmod 0755 /usr/local/sbin/vpnpanel-hy2-reload
  cat >/etc/systemd/system/vpnpanel-cert.service <<UNIT
[Unit]
Description=Copy TLS certificate for Hysteria 2

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/vpnpanel-cert $1
UNIT
  cat >/etc/systemd/system/vpnpanel-cert.timer <<'UNIT'
[Unit]
Description=Daily certificate check

[Timer]
OnCalendar=daily
RandomizedDelaySec=3h
Persistent=true

[Install]
WantedBy=timers.target
UNIT
  printf 'net.core.rmem_max=16777216\nnet.core.wmem_max=16777216\n' >/etc/sysctl.d/90-vpnpanel.conf
  sysctl -q -p /etc/sysctl.d/90-vpnpanel.conf || echo "$(t "Буферы UDP изменить не удалось, продолжаю." "Could not change the UDP buffers, continuing.")"
  systemctl daemon-reload
  /usr/local/sbin/vpnpanel-cert "$1"
  systemctl enable --now vpnpanel-cert.timer >/dev/null 2>&1
  if command -v ufw >/dev/null && ufw status | grep -q "^Status: active"; then
    ufw allow 443/udp >/dev/null
  fi
}

# Вызывать после "vpnpanel render", когда hy2.yaml уже создан.
start_hysteria() {
  systemctl enable vpnpanel-hy2 vpnpanel-hy2-reload.path >/dev/null 2>&1
  systemctl restart vpnpanel-hy2-reload.path vpnpanel-hy2
}

# Hysteria целиком: из install.sh и по кнопке «Установить» в панели.
add_hysteria() { # домен папка-репозитория
  setup_hysteria "$1" "$2"
  runuser -u vpnpanel -- env XRAY_LOCATION_ASSET=/usr/local/share/xray /usr/local/bin/vpnpanel render
  echo "== $(t "Запускаю Hysteria" "Starting Hysteria")"
  start_hysteria
  if [ -x /usr/local/sbin/vpnpanel-net ]; then /usr/local/sbin/vpnpanel-net; fi
}

# Команда полного удаления, чтобы не искать репозиторий.
install_uninstaller() { # папка репозитория
  if [ -f "$1/uninstall.sh" ]; then install -m 0755 "$1/uninstall.sh" /usr/local/sbin/airgate-uninstall; fi
}

# Помощник с правами root. Панель кладёт одну строку в файл task, а помощник
# принимает только перечисленные ниже команды и сам проверяет их.
LIBDIR=/usr/local/lib/vpnpanel

# Xray перезапускается только по просьбе панели: изменения одних пользователей
# она передаёт работающему Xray сама.
setup_reload() {
  cat >/usr/local/sbin/vpnpanel-reload <<'SH'
#!/bin/sh
# Повторяет перезапуск, если во время него попросили ещё раз.
f=/var/lib/vpnpanel/xray.restart
while :; do
  a=$(cat "$f" 2>/dev/null)
  systemctl restart vpnpanel-xray || exit 1
  [ "$a" = "$(cat "$f" 2>/dev/null)" ] && break
done
SH
  chmod 0755 /usr/local/sbin/vpnpanel-reload
  cat >/etc/systemd/system/vpnpanel-reload.path <<'UNIT'
[Unit]
Description=Watch Xray restart requests

[Path]
PathChanged=/var/lib/vpnpanel/xray.restart

[Install]
WantedBy=multi-user.target
UNIT
  systemctl daemon-reload
  systemctl enable vpnpanel-reload.path >/dev/null 2>&1
  systemctl restart vpnpanel-reload.path
}

setup_helper() { # папка репозитория
  install_uninstaller "$1"
  keep_nginx_running
  if ! command -v nft >/dev/null; then DEBIAN_FRONTEND=noninteractive apt-get install -y -qq nftables >/dev/null; fi
  if ! command -v logrotate >/dev/null; then
    DEBIAN_FRONTEND=noninteractive apt-get install -y -qq logrotate >/dev/null || echo "logrotate не установился / not installed"
  fi
  if [ -d /etc/logrotate.d ]; then
    cat >/etc/logrotate.d/vpnpanel <<'ROTATE'
/var/log/vpnpanel/xray-error.log {
	su vpnpanel-xray vpnpanel
	size 5M
	rotate 2
	missingok
	notifempty
	compress
	copytruncate
}
ROTATE
    chmod 0644 /etc/logrotate.d/vpnpanel
  fi
  if [ "$(cd "$1" && pwd)" != "$LIBDIR" ]; then
    rm -rf "$LIBDIR"
    install -d -m 0755 "$LIBDIR"
    install -m 0755 "$1/vpnpanel" "$1/telegram.sh" "$1/maintain.sh" "$LIBDIR/"
    install -m 0644 "$1/lib.sh" "$1/release.pub" "$LIBDIR/"
    cp -r "$1/site" "$LIBDIR/site"
    chmod -R u=rwX,go=rX "$LIBDIR/site"
  fi
  install -d -m 0750 -o root -g vpnpanel /var/lib/vpnpanel-task

  cat >/usr/local/sbin/vpnpanel-task <<'SH'
#!/bin/bash
# Всё в функции: обновление панели переписывает этот файл во время работы.
main() {
set -u
req=/var/lib/vpnpanel/task
out=/var/lib/vpnpanel-task
[ -e "$req" ] || [ -L "$req" ] || exit 0
# Читаем от имени панели: подменённая ссылка не откроет чужие файлы.
line="$(runuser -u vpnpanel -- head -c 200 "$req" 2>/dev/null | head -n 1)"
rm -f "$req"
read -r cmd a b c extra <<<"$line"
name='^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$'
run=()
case "$cmd" in
  net) [ -z "$a" ] && run=(/usr/local/sbin/vpnpanel-net) ;;
  awg) [ "$a" = install ] && [ -z "$b" ] && run=(/usr/local/sbin/vpnpanel-awg-setup) ;;
  web) [ -z "$a" ] && run=(bash -c '. /usr/local/lib/vpnpanel/lib.sh; restart_web') ;;
  hysteria)
    if [ "$a" = install ] && [ -z "$b" ]; then
      domain="$(runuser -u vpnpanel -- /usr/local/bin/vpnpanel info | sed -E 's#.*https://([^/]+)/.*#\1#')"
      [[ "$domain" =~ $name ]] &&
        run=(bash -c 'set -euo pipefail; . /usr/local/lib/vpnpanel/lib.sh; add_hysteria "$1" /usr/local/lib/vpnpanel' _ "$domain")
    fi ;;
  maintain)
    if [[ "$a" =~ ^(check|key|modules|system|panel|restart)$ ]] && [ -z "$b" ]; then
      run=(bash /usr/local/lib/vpnpanel/maintain.sh "$a")
    fi ;;
  swap)
    if [[ "$a" =~ ^(1|2|4)$ ]] && [ -z "$b" ]; then
      run=(bash /usr/local/lib/vpnpanel/maintain.sh swap "$a")
    fi ;;
  telegram)
    if [ "$a" = off ] && [ -z "$b" ]; then
      run=(bash /usr/local/lib/vpnpanel/telegram.sh off)
    elif [ "$a" = on ] && [[ "$b" =~ $name ]] && { [ -z "$c" ] || [[ "$c" =~ $name ]]; } && [ -z "$extra" ]; then
      run=(bash /usr/local/lib/vpnpanel/telegram.sh "$b" ${c:+"$c"})
    fi ;;
esac
umask 027
status() { echo "$1 $cmd${what:+ $what}" >"$out/result"; chgrp vpnpanel "$out/result"; }
what=""
if [ "$cmd" = maintain ]; then what="$a"; fi
[ "${#run[@]}" -gt 0 ] || { echo "неизвестная заявка отклонена" >&2; exit 0; }
: >"$out/log"; chgrp vpnpanel "$out/log"
status running
sleep 2 # панель успевает ответить браузеру
if "${run[@]}" 2>&1 | sed -uE 's/[0-9a-f]{32,}/<скрыто>/g' >>"$out/log"; [ "${PIPESTATUS[0]}" = 0 ]; then
  status ok
else
  status error
fi
}
main; exit
SH

  cat >/usr/local/sbin/vpnpanel-net <<'SH'
#!/bin/bash
# Правила сети панели: смена портов Hysteria и выход в интернет для AmneziaWG.
set -euo pipefail
read -r hy from to awg mtu <<<"$(runuser -u vpnpanel -- /usr/local/bin/vpnpanel ports)"
[[ "$hy $from $to $awg $mtu" =~ ^[0-9]+\ [0-9]+\ [0-9]+\ [0-9]+\ [0-9]+$ ]]
hop=""
if [ "$from" -gt 0 ]; then hop="udp dport $from-$to redirect to :$hy"; fi
panel_uid="$(id -u vpnpanel)"
nft -f - <<NFT
table inet vpnpanel
delete table inet vpnpanel
table inet vpnpanel {
	# API Xray умеет добавлять пользователей: к нему ходят только панель и root.
	chain output {
		type filter hook output priority filter; policy accept;
		ip daddr 127.0.0.1 tcp dport 10085 meta skuid != { 0, $panel_uid } reject with tcp reset
	}
	chain pre {
		type nat hook prerouting priority dstnat; policy accept;
		$hop
	}
	chain post {
		type nat hook postrouting priority srcnat; policy accept;
		ip saddr 10.66.66.0/24 oifname != "vpnawg" masquerade
	}
	# Устройства AmneziaWG не должны доставать до служб сервера и частных сетей.
	chain input {
		type filter hook input priority filter; policy accept;
		iifname "vpnawg" ct state new meta l4proto != icmp drop
	}
	chain forward {
		type filter hook forward priority filter; policy accept;
		iifname "vpnawg" ip daddr { 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 169.254.0.0/16, 100.64.0.0/10, 127.0.0.0/8 } drop
	}
}
NFT
if command -v ufw >/dev/null && ufw status | grep -q "^Status: active"; then
  # Открытые порты записываются, чтобы после смены порта закрыть прежний.
  opened=/var/lib/vpnpanel-task/ufw-udp
  want="$hy"
  if [ "$awg" -gt 0 ]; then want="$want $awg"; fi
  for p in $(cat "$opened" 2>/dev/null || true); do
    [[ "$p" =~ ^[0-9]+$ ]] || continue
    case " $want " in *" $p "*) ;; *) ufw delete allow "$p/udp" >/dev/null || true ;; esac
  done
  ufw allow "$hy/udp" >/dev/null
  if [ "$awg" -gt 0 ]; then
    ufw allow "$awg/udp" >/dev/null
    ufw route allow in on vpnawg >/dev/null
  fi
  echo "$want" >"$opened"
fi
note=""
if [ "$awg" -gt 0 ]; then note=", AmneziaWG $awg"; fi
echo "порт Hysteria $hy${hop:+, смена портов $from-$to}$note"
SH

  cat >/usr/local/sbin/vpnpanel-awg-sync <<'SH'
#!/bin/bash
# Применяет настройки AmneziaWG. Принимаются только строки из списка ниже:
# никаких команд из настроек панели с правами root не выполняется.
set -euo pipefail
conf="$(runuser -u vpnpanel -- /usr/local/bin/vpnpanel awgconf)"
down() { ip link del vpnawg 2>/dev/null || true; rm -f /run/vpnpanel-awg.sum /run/vpnpanel-awg.conf; }
if [ "$conf" = "# off" ]; then down; exit 0; fi
allowed='^(\[Interface\]|\[Peer\]|(PrivateKey|PublicKey|PresharedKey|HeaderProtectionKey) = [A-Za-z0-9+/]{43}=|ListenPort = [0-9]{1,5}|(Jc|Jmin|Jmax|S[1-4]) = [0-9]{1,4}|H[1-4] = [0-9]{1,10}(-[0-9]{1,10})?|I1 = (<[a-z0-9 ]+>)+|RandomTrailers = on|AllowedIPs = 10\.66\.66\.[0-9]{1,3}/32)$'
if grep -qvE "$allowed" <<<"$conf"; then echo "в настройках AmneziaWG недопустимая строка" >&2; exit 1; fi
read -r _ _ _ _ mtu <<<"$(runuser -u vpnpanel -- /usr/local/bin/vpnpanel ports)"
[[ "$mtu" =~ ^[0-9]{4}$ ]]
(umask 077; printf '%s\n' "$conf" >/run/vpnpanel-awg.conf)
# Смена общих параметров требует пересоздать интерфейс, смена устройств нет.
sum="$(sed '/^\[Peer\]/,$d' /run/vpnpanel-awg.conf | sha256sum) $mtu"
if [ -e /sys/class/net/vpnawg ] && [ "$sum" = "$(cat /run/vpnpanel-awg.sum 2>/dev/null)" ]; then
  awg syncconf vpnawg /run/vpnpanel-awg.conf
else
  down
  (umask 077; printf '%s\n' "$conf" >/run/vpnpanel-awg.conf)
  ip link add dev vpnawg type amneziawg
  awg setconf vpnawg /run/vpnpanel-awg.conf || { down; exit 1; }
  ip address add 10.66.66.1/24 dev vpnawg
  ip link set mtu "$mtu" up dev vpnawg
  echo "$sum" >/run/vpnpanel-awg.sum
fi
rm -f /run/vpnpanel-awg.conf
SH

  rm -f /var/lib/vpnpanel-task/awg-handshakes # писала прежняя версия
  cat >/usr/local/sbin/vpnpanel-awg-stats <<'SH'
#!/bin/sh
# Только открытые ключи и счётчики байт, без секретов.
out=/var/lib/vpnpanel-task
while :; do
  if [ -e /sys/class/net/vpnawg ]; then
    awg show vpnawg transfer >"$out/awg-transfer.tmp" && chgrp vpnpanel "$out/awg-transfer.tmp" &&
      chmod 0640 "$out/awg-transfer.tmp" && mv "$out/awg-transfer.tmp" "$out/awg-transfer"
  fi
  sleep 5
done
SH

  cat >/usr/local/sbin/vpnpanel-awg-setup <<'SH'
#!/bin/bash
# Ставит модуль ядра AmneziaWG из официального репозитория проекта.
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
if ! command -v awg >/dev/null || ! modinfo amneziawg >/dev/null 2>&1; then
  # Без Use-Pty и -qq apt пишет, что качает и ставит: это видно в панели.
  echo "== Обновляю список пакетов"
  apt-get update -q
  echo "== Скачиваю и ставлю заголовки ядра"
  apt-get -o Dpkg::Use-Pty=0 install -y -q software-properties-common "linux-headers-$(uname -r)"
  echo "== Подключаю репозиторий Amnezia"
  add-apt-repository -y ppa:amnezia/ppa
  apt-get update -q
  echo "== Скачиваю и собираю модуль AmneziaWG (несколько минут)"
  apt-get -o Dpkg::Use-Pty=0 install -y -q amneziawg amneziawg-tools
fi
echo "== Запускаю AmneziaWG"
modprobe amneziawg || { echo "Модуль не загрузился. Обновите ядро, перезагрузите сервер и повторите."; exit 1; }
echo "net.ipv4.ip_forward=1" >/etc/sysctl.d/91-vpnpanel-awg.conf
sysctl -q -p /etc/sysctl.d/91-vpnpanel-awg.conf
/usr/local/sbin/vpnpanel-net
/usr/local/sbin/vpnpanel-awg-sync
install -m 0640 -g vpnpanel /dev/null /var/lib/vpnpanel-task/awg-ready
systemctl enable vpnpanel-awg vpnpanel-awg-sync.path
systemctl restart vpnpanel-awg vpnpanel-awg-sync.path
echo "AmneziaWG установлен"
SH

  cat >/etc/systemd/system/vpnpanel-awg.service <<'UNIT'
[Unit]
Description=AmneziaWG for VPN panel
After=network-online.target
Wants=network-online.target

[Service]
ExecStartPre=/usr/local/sbin/vpnpanel-awg-sync
ExecStart=/usr/local/sbin/vpnpanel-awg-stats
ExecStopPost=-/usr/sbin/ip link del vpnawg
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
UNIT
  cat >/etc/systemd/system/vpnpanel-awg-sync.service <<'UNIT'
[Unit]
Description=Apply AmneziaWG settings
StartLimitIntervalSec=0

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/vpnpanel-awg-sync
UNIT
  cat >/etc/systemd/system/vpnpanel-awg-sync.path <<'UNIT'
[Unit]
Description=Watch AmneziaWG settings

[Path]
PathChanged=/var/lib/vpnpanel/awg.sync

[Install]
WantedBy=multi-user.target
UNIT
  chmod 0755 /usr/local/sbin/vpnpanel-task /usr/local/sbin/vpnpanel-net /usr/local/sbin/vpnpanel-awg-*

  cat >/etc/systemd/system/vpnpanel-task.service <<'UNIT'
[Unit]
Description=Root helper for VPN panel requests
StartLimitIntervalSec=0

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/vpnpanel-task
TimeoutStartSec=15min
# Остановленная посреди работы задача не должна числиться выполняющейся.
ExecStopPost=-/bin/sh -c 'f=/var/lib/vpnpanel-task/result; grep -q "^running " "$$f" && sed -i "s/^running /error /" "$$f" && chgrp vpnpanel "$$f" && chmod 0640 "$$f"'
UNIT
  cat >/etc/systemd/system/vpnpanel-task.path <<'UNIT'
[Unit]
Description=Watch VPN panel requests

[Path]
PathExists=/var/lib/vpnpanel/task

[Install]
WantedBy=multi-user.target
UNIT
  cat >/etc/systemd/system/vpnpanel-net.service <<'UNIT'
[Unit]
Description=UDP ports for VPN panel
After=network-online.target ufw.service
Wants=network-online.target

[Service]
Type=oneshot
# Задача, прерванная перезагрузкой, не должна вечно числиться выполняющейся.
ExecStartPre=-/bin/sh -c '[ "$$(systemctl show -p ActiveState --value vpnpanel-task.service)" = activating ] || rm -f /var/lib/vpnpanel-task/result'
ExecStart=/usr/local/sbin/vpnpanel-net

[Install]
WantedBy=multi-user.target
UNIT
  # Идущую задачу (обновление из панели) не трогаем.
  if [ "$(systemctl show -p ActiveState --value vpnpanel-task.service 2>/dev/null)" != activating ]; then
    rm -f /var/lib/vpnpanel-task/result
  fi
  setup_reload
  # Панель меняет сайт сама.
  chown -R vpnpanel:vpnpanel "$SITE"
  install -d -m 0755 /etc/systemd/system/vpnpanel.service.d
  printf '[Service]\nReadWritePaths=%s\n' "$SITE" >/etc/systemd/system/vpnpanel.service.d/site.conf
  systemctl daemon-reload
  systemctl restart vpnpanel
  systemctl enable --now vpnpanel-task.path >/dev/null 2>&1
  systemctl enable vpnpanel-net >/dev/null 2>&1
  systemctl restart vpnpanel-net
  if [ -e /var/lib/vpnpanel-task/awg-ready ]; then systemctl restart vpnpanel-awg vpnpanel-awg-sync.path; fi
}

# ---- Подписанные выпуски ----------------------------------------------------
# Готовый файл панели лежит не в main, а в ветке builds вместе с release.manifest
# (версия, коммит исходников, сумма файла) и release.manifest.sig (Ed25519).
# Открытый ключ release.pub закреплён при установке; подпись ставит только владелец.

# manifest_field ФАЙЛ ИМЯ: значение поля манифеста.
manifest_field() { awk -v k="$2" '$1==k {print $2}' "$1"; }

# release_verify КЛЮЧ КАТАЛОГ: подпись верна и сумма файла vpnpanel совпадает с манифестом.
release_verify() {
  local pub="$1" d="$2"
  [ -f "$pub" ] && [ -f "$d/release.manifest" ] && [ -f "$d/release.manifest.sig" ] && [ -f "$d/vpnpanel" ] || return 1
  openssl pkeyutl -verify -pubin -inkey "$pub" -rawin -in "$d/release.manifest" -sigfile "$d/release.manifest.sig" >/dev/null 2>&1 || return 1
  [ "$(manifest_field "$d/release.manifest" sha256)" = "$(sha256sum "$d/vpnpanel" | cut -d' ' -f1)" ]
}

# fetch_release КАТАЛОГ: берёт подписанную сборку из ветки builds рядом стоящего клона,
# проверяет подпись и кладёт файл в КАТАЛОГ/vpnpanel. Ключ: уже установленный, иначе из клона.
fetch_release() {
  local here="$1" pub tmp ver
  pub=/usr/local/lib/vpnpanel/release.pub
  [ -f "$pub" ] || pub="$here/release.pub"
  tmp="$(mktemp -d)"
  if [ -f "$here/release.manifest.sig" ] && [ -f "$here/vpnpanel" ]; then
    cp "$here/release.manifest" "$here/release.manifest.sig" "$here/vpnpanel" "$tmp/"
  else
    # Ключ доступа, которым владелец клонировал (~/.ssh/vpnpanel), под sudo и root подхватываем сами.
    if [ -z "${GIT_SSH_COMMAND:-}" ]; then
      local k
      for k in "${SUDO_USER:+$(getent passwd "$SUDO_USER" | cut -d: -f6)/.ssh/vpnpanel}" "$HOME/.ssh/vpnpanel" /root/.ssh/vpnpanel; do
        [ -n "$k" ] && [ -f "$k" ] && { export GIT_SSH_COMMAND="ssh -i $k -o IdentitiesOnly=yes"; break; }
      done
    fi
    git -C "$here" fetch -q --depth 1 origin builds \
      || { rm -rf "$tmp"; echo "не удалось получить ветку builds из репозитория (нужен тот же ключ доступа, что при клонировании)" >&2; return 1; }
    git -C "$here" archive FETCH_HEAD | tar -x -C "$tmp"
  fi
  if ! release_verify "$pub" "$tmp"; then
    rm -rf "$tmp"; echo "подпись сборки не прошла проверку: файл не будет установлен" >&2; return 1
  fi
  ver="$(sed -n 's/^const release = "\(.*\)"/\1/p' "$here/src/updates.go")"
  if [ "$(manifest_field "$tmp/release.manifest" version)" != "$ver" ]; then
    rm -rf "$tmp"; echo "версия сборки не совпадает с исходниками ($ver): повторите git pull" >&2; return 1
  fi
  install -m 0755 "$tmp/vpnpanel" "$here/vpnpanel"
  rm -rf "$tmp"
}

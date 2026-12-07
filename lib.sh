# Общие функции install.sh и update.sh.
SITE=/var/www/vpnpanel-site
SITE_SUM=/etc/vpnpanel.site.sha256

# Ставит сайт из репозитория. Если вы меняли файлы сайта, он не трогается.
install_site() {
  if [ -f "$SITE/index.html" ] && ! grep -q "A small personal page" "$SITE/index.html"; then
    if [ ! -f "$SITE_SUM" ] || ! (cd "$SITE" && sha256sum --quiet -c "$SITE_SUM" >/dev/null 2>&1); then
      echo "Сайт изменён вами, оставляю как есть."
      return 0
    fi
  fi
  rm -rf "$SITE"
  install -d -m 0755 "$SITE"
  cp -r "$1/site/." "$SITE/"
  chmod -R u=rwX,go=rX "$SITE"
  (cd "$SITE" && find . -type f -print0 | sort -z | xargs -0 sha256sum) >"$SITE_SUM"
}

write_caddyfile() { # домен секретный-путь
  cat >/etc/caddy/Caddyfile <<CADDY
{
	admin off
	auto_https disable_redirects
	servers {
		protocols h1 h2
	}
}

http://$1 {
	redir https://$1{uri} 308
}

https://$1:8444 {
	bind 127.0.0.1
	tls {
		issuer acme {
			disable_tlsalpn_challenge
		}
	}
	encode gzip
	handle /$2/* {
		reverse_proxy 127.0.0.1:2096
	}
	handle /s/* {
		reverse_proxy 127.0.0.1:2096
	}
	handle {
		root * $SITE
		file_server
	}
	handle_errors {
		root * $SITE
		rewrite * /404.html
		file_server
	}
}
CADDY
  caddy validate --adapter caddyfile --config /etc/caddy/Caddyfile >/dev/null
}

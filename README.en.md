<p align="center"><img src="docs/banner.svg" alt="AirGate" width="100%"></p>


[Русский](README.md) · **English**

A lightweight personal VPN web panel for a single server: three profiles on port 443, user management from a phone, and an ordinary website instead of a "VPN here" sign.

**Status:** experimental beta. The self-test of the VPN profiles passes on the server. The Telegram web proxy works from home and mobile networks in Russia.

> The panel interface and the website are in Russian; the installer speaks Russian or English.

## Features

### Protocols

- **Protocols:** VLESS + XHTTP + REALITY, VLESS + Vision + REALITY, Hysteria 2, VLESS + XHTTP + TLS, optionally AmneziaWG (3.1 or 2.0). Each can be switched off.
- **Protocol settings:** XHTTP, Hysteria 2 port and port hopping, Salamander obfuscation, speed limits, AmneziaWG parameters.
- **Expert mode:** fine tuning of every protocol. Leave it keeping the changes, undo all of them, or return to the base configuration.
- **No VLESS interruptions:** adding and enabling users does not restart Xray. A restart is needed only when access is revoked from someone who is connected, or protocol settings change.
- **Telegram proxy (optional):** web proxy on port 443, installed from the panel.

<img src="docs/protocols.png" alt="Protocol settings" width="100%">

### Users

- **New user:** a window takes the name and the protocols, with all on or all off at once.
- **Users:** add, rename, disable, delete; QR code, subscription link, AmneziaWG config.
- **Per-user protocols:** XHTTP, Vision, Hysteria 2, AmneziaWG and the Telegram proxies can be switched for each user.
- **Clash / Mihomo:** a separate `?clash` link (and the normal subscription for Clash clients) returns a YAML profile with VLESS Vision and Hysteria 2 (DNS, auto choice, Russian sites direct, traffic left).
- **New subscription link:** one button, optionally with new keys.
- **Connections and devices:** who is online and over which protocol; which apps have downloaded the subscription.
- **Traffic:** per user, this month and total.

| List | AmneziaVPN key | for a user with AmneziaWG: a `vpn://` key carrying the user name; the `.conf` file is named after the user too |
| User page |
| --- | --- |
| <img src="docs/users.png" alt="User list"> | <img src="docs/user.png" alt="User page"> |

<img src="docs/adduser.png" alt="Add user window" width="100%">

### Cover site

- **Nginx:** certificates from certbot, installed, configured and renewed automatically; a server that ran Caddy is moved over by the update and rolled back if a check fails.
- **Camouflage website:** a generator that works from your texts (10 layouts, preview), upload your own site as a ZIP, roll back, certificate status. Scripts on the site do not run.
- **Site check:** every 5 minutes; a warning on the Server tab if a site does not open or its certificate is not renewed.

<img src="docs/site.png" alt="Site generator with preview" width="100%">

### Server and maintenance

- **Server load:** CPU, memory, swap, disk, network speed and connections per protocol with graphs over 2 minutes to 12 hours; state, uptime and memory of each module; server addresses. History is kept in memory and starts over when the panel restarts.
- **Panel:** password change, time zone choice, hidden behind a random address. Settings and the site section are split into tabs; there is a phone layout.
- **From Settings:** version check, separate updates of the modules, the system packages and the panel itself (with a read-only repository key), restart of the services, and switching the VPN off while the website and the panel stay up. System packages have no automatic rollback.
- **Installing modules from the panel:** the stage, download percentage and installer output show in the protocol row.
- **Full removal:** one command, `sudo airgate-uninstall`.
- **In-place update:** keys, users and the password are kept; on failure the previous version is restored.
- **Migration:** settings export to a single file.

<img src="docs/server.png" alt="Server tab: status and load" width="100%">

### On a phone

<p align="center">
  <img src="docs/mobile-server.png" alt="Phone: server load" width="30%">
  <img src="docs/mobile-users.png" alt="Phone: users" width="30%">
  <img src="docs/mobile-menu.png" alt="Phone: side menu" width="30%">
</p>

<sub>Screenshots show sample data.</sub>

## How it works

```mermaid
flowchart LR
  classDef gate fill:#2f66e8,stroke:#2f66e8,color:#fff
  classDef node fill:#e8effd,stroke:#2f66e8,color:#0a1120
  C([Devices]) -->|TCP 443| X[Xray: VLESS + REALITY]
  C -->|UDP 443| H[Hysteria 2]
  B([Browser]) -->|TCP 443| X
  X -->|no VPN key| W[Nginx: website and certificate]
  W -->|secret path| P[Panel in Go]
  P -.->|config| X
  P -.->|config| H
  X --> I((Internet))
  H --> I
  class X,H,W node
  class P gate
```

## Installation

You need a clean Ubuntu 26.04 or 24.04 server (amd64) and a domain with an A record pointing to it
(no Cloudflare proxying, no AAAA record unless IPv6 is set up). Ports 80 and 443 must be free;
UDP 443 must also be open in the hosting firewall, as must any other UDP port chosen in the panel.

**1.** On the server, create a read-only key for this repository:

```bash
mkdir -p -m 700 ~/.ssh
[ -f ~/.ssh/vpnpanel ] || ssh-keygen -q -t ed25519 -f ~/.ssh/vpnpanel -N ""
ssh-keygen -F github.com >/dev/null 2>&1 || echo "github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl" >> ~/.ssh/known_hosts
cat ~/.ssh/vpnpanel.pub
```

**2.** Add that line in *Settings → Deploy keys*. Leave *Allow write access* unchecked.

**3.** Install. The script asks for the language, the main domain and what to install right away: Hysteria 2, AmneziaWG, the Telegram proxy (it needs one more domain) and daily copies of the settings (off by default). Answer yes or no (y or n). Anything skipped can be added in the panel. The panel address and password appear at the very end:

```bash
sudo apt-get update -qq && sudo DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=l apt-get install -y -qq git
GIT_SSH_COMMAND="ssh -i ~/.ssh/vpnpanel" git clone git@github.com:maratrubinov-creator/vpnpanel.git
git -C vpnpanel config core.sshCommand "ssh -i ~/.ssh/vpnpanel -o IdentitiesOnly=yes"
sudo bash vpnpanel/install.sh
```

The GitHub host key is added in step 1, so ssh does not ask about it.
Save the panel address and password.

**4.** Open a user in the panel and add its subscription to v2rayNG, v2rayN or Happ.
Use a recent app (Xray core 26.3.27 or newer).

**5.** To update the panel with a button, give it its own key: Settings → Updates → repository access → create the key (the panel interface is in Russian: «Настройки» → «Обновления» → «Доступ к репозиторию панели» → «Создать ключ»). Add it in *Settings → Deploy keys* without write access (a second key, separate from the one in step 1), then check versions. Without it the latest version of the panel stays empty.

## Update

In the panel: check versions, then update the panel (needs the key from step 5). Or on the server:

```bash
GIT_SSH_COMMAND="ssh -i ~/.ssh/vpnpanel" git -C ~/vpnpanel pull && sudo bash ~/vpnpanel/update.sh
```

## Telegram proxies

The web proxy runs on [telemt](https://github.com/telemt/telemt). It needs one more name with an A record pointing to the same server, for example `tg.domain`.

```bash
sudo bash ~/vpnpanel/telegram.sh tg.domain   # on
sudo bash ~/vpnpanel/telegram.sh off         # off
```

While the proxy is on, nginx owns port 443 and routes connections by name:

| Name | Goes to |
| --- | --- |
| `tg.domain` | nginx (HTTPS), then telemt (web proxy) |
| everything else | Xray |

The `tg://` link appears on every user's page. Disabling or deleting a user revokes it.

## Commands

| Task | Command |
| --- | --- |
| Panel address | `sudo -u vpnpanel vpnpanel info` |
| Reset a forgotten password | `sudo -u vpnpanel vpnpanel passwd && sudo systemctl restart vpnpanel` |
| User limits | on the user page: the last day of access and a monthly traffic quota; the panel switches the user off and back on |
| User page | the subscription link with `?page`: QR code, link, a short guide, expiry and quota; no scripts |
| Swap | if there is none, Settings → System creates a 1, 2 or 4 GB swap file |
| Settings copies | one a day, off by default (turn on at install or in Settings → System, keeps 3–30); download: Settings → System |
| Appearance | Fluent 2 styling: light and dark theme (follows the system setting), high contrast |
| Move to a new server | `sudo bash install.sh vpnpanel-backup.json` |
| Remove everything: the panel, all components, settings and copies | `sudo airgate-uninstall` |

## Privileges

The panel runs without root. Installing Hysteria 2, AmneziaWG and the Telegram proxy, updates, opening ports and restarting the web
server are done by a separate helper that accepts only these commands and validates their arguments itself.

## Not verified yet, and limitations

- Hysteria 2 and the Telegram proxies still restart when their user list changes.
- Connection counts are approximate: VLESS by distinct IP addresses, Hysteria by number of clients, AmneziaWG by traffic within the last 45 seconds. Telegram proxies are not counted. Verified on a server: VLESS, Hysteria 2 and AmneziaWG connections show up; the current refresh timings have not been measured.
- The device list is built from subscription requests. Without an ID from the app, equal phones cannot be told apart. There is no device limit.
- The installer with the module choice and `airgate-uninstall` have been run on a server; the progress in the protocol row has not.
- If the installation stops after the settings are created, the password is not shown: remove everything and install again.
- Restoring from the settings file and certificate renewal have not been tested on a server.
- MTProto Fake TLS is removed from the panel: it does not connect on Russian networks. The code stays in the project.
- The protocol switches have been tested on a server; a disabled Hysteria 2 across a server reboot has not.
- Resistance of the VPN profiles to blocking has not been seriously tested.
- Verified on a server: AmneziaWG, password change, traffic counters, Hysteria 2 obfuscation, site template and rollback. Not yet tested: connecting from outside through the port-hopping range, uploading your own ZIP, installing Telegram from the panel.
- The AmneziaWG module comes from `ppa:amnezia/ppa`; after a kernel update it is rebuilt and may need a reboot.
- The self-test runs inside the server. Check reachability from your own network with a device.
- The panel domain and the VLESS port cannot be changed from the panel.
- The move from Caddy to Nginx is checked with a dry run only; it is not confirmed on a real server yet.
- The default website is the same in every copy. Replace it in the «Сайт» section: an update does not overwrite a modified site.

## Layout

| Path | Contents |
| --- | --- |
| `src/` | The panel, Go without external libraries: `web.go` (sign-in and protection), `pages.go` (what is shown), `actions*.go` (buttons by tab) |
| `site/`, `ready/`, `sites.sh` | The camouflage site and three ready-made sites for the three domains |
| `install.sh`, `update.sh`, `uninstall.sh`, `lib.sh` | Installation and maintenance |
| `release.pub`, `tools/sign.sh` | Public key for release signatures and the signing script |
| `CHANGELOG.en.md` | Version history; the *Releases* tab is built from it |

Tests:

```bash
cd src && go test ./...
```

The owner builds and signs the `vpnpanel` binary: it lives in the `builds` branch with its signature, not in `main`. The installer and the "Update panel" button verify the signature with the public key `release.pub`, so a foreign or altered build is rejected.

Settings are stored in a JSON file. Xray v26.11.9, Hysteria v2.14.0, telemt 3.5.17, nginx and certbot from Ubuntu.

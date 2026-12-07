# VPN panel

[Русский](README.md) · **English**

A lightweight personal VPN web panel for a single server: three profiles on port 443, device management from a phone, and an ordinary website instead of a "VPN here" sign.

**Status:** experimental beta. The self-test of all three VPN profiles passes on the server. The Telegram proxies install, but do not yet connect from a mobile network in Russia.

> The panel interface, the installer messages and the website are in Russian.

<img src="docs/server.png" alt="Server tab: status and load" width="100%">

| Protocols | Devices |
| --- | --- |
| <img src="docs/protocols.png" alt="Protocol switches, dark theme"> | <img src="docs/devices.png" alt="Device list, Ocean theme"> |

<p align="center">
  <img src="docs/mobile-server.png" alt="Phone: server load" width="30%">
  <img src="docs/mobile-protocols.png" alt="Phone: protocols" width="30%">
  <img src="docs/mobile-menu.png" alt="Phone: side menu" width="30%">
</p>

<sub>Screenshots show sample data.</sub>

## Features

- **Three profiles:** VLESS + XHTTP + REALITY, VLESS + Vision + REALITY, Hysteria 2.
- **Protocols:** each can be switched off and on in the protocols tab.
- **Devices:** add, rename, disable, delete, show a QR code and a subscription link.
- **Camouflage:** a visitor to the domain sees a notes website. The panel hides behind a random address.
- **Server load:** CPU (with core count), RAM, disk and network with one-hour graphs.
- **Themes:** seven, picked from the menu at the top and remembered by the browser.
- **Telegram proxies (optional):** web proxy and MTProto Fake TLS on port 443.
- **In-place update:** keys, devices and the password are kept; on failure the previous version is restored.
- **Migration:** settings export to a single file.

## How it works

```mermaid
flowchart LR
  C([Devices]) -->|TCP 443| X[Xray: VLESS + REALITY]
  C -->|UDP 443| H[Hysteria 2]
  B([Browser]) -->|TCP 443| X
  X -->|no VPN key| W[Caddy: website and certificate]
  W -->|secret path| P[Panel in Go]
  P -.->|config| X
  P -.->|config| H
  X --> I((Internet))
  H --> I
```

## Installation

You need a clean Ubuntu 26.04 or 24.04 server (amd64) and a domain with an A record pointing to it
(no Cloudflare proxying, no AAAA record unless IPv6 is set up). Ports 80 and 443 must be free;
UDP 443 must also be open in the hosting firewall.

**1.** On the server, create a read-only key for this repository:

```bash
ssh-keygen -t ed25519 -f ~/.ssh/vpnpanel -N ""
cat ~/.ssh/vpnpanel.pub
```

**2.** Add that line in *Settings → Deploy keys*. Leave *Allow write access* unchecked.

**3.** Install:

```bash
sudo apt-get update && sudo apt-get install -y git
GIT_SSH_COMMAND="ssh -i ~/.ssh/vpnpanel" git clone git@github.com:maratrubinov-creator/vpnpanel.git
sudo bash vpnpanel/install.sh your.domain
```

On the first connection, compare the github.com fingerprint with GitHub's documentation.
Save the panel address and password.

**4.** Open a device in the panel and add its subscription to v2rayNG, v2rayN or Happ.
Use a recent app (Xray core 26.3.27 or newer).

## Update

```bash
GIT_SSH_COMMAND="ssh -i ~/.ssh/vpnpanel" git -C ~/vpnpanel pull && sudo bash ~/vpnpanel/update.sh
```

## Telegram proxies

Web proxy and MTProto Fake TLS powered by [telemt](https://github.com/telemt/telemt).
Two more names with A records to the same server are needed, for example `tg.domain` and `tgs.domain`.

```bash
sudo bash ~/vpnpanel/telegram.sh tg.domain tgs.domain   # on
sudo bash ~/vpnpanel/telegram.sh off                    # off
```

While the proxies are on, nginx takes port 443 and routes connections by server name:

| Name | Goes to |
| --- | --- |
| `tg.domain` | nginx (HTTPS), then telemt (web proxy) |
| `tgs.domain` | telemt (Fake TLS); outsiders see the website |
| anything else | Xray |

`tg://` links appear on each device page. Disabling or deleting a device revokes them too.

## Commands

| Task | Command |
| --- | --- |
| Panel address | `sudo -u vpnpanel vpnpanel info` |
| New password | `sudo -u vpnpanel vpnpanel passwd && sudo systemctl restart vpnpanel` |
| Move to a new server | `sudo bash install.sh your.domain vpnpanel-backup.json` |
| Remove everything | `sudo bash uninstall.sh` |

## Not verified yet, and limitations

- Restoring from the settings file and certificate renewal have not been tested on a server.
- The Telegram proxies do not connect from a mobile network in Russia (they work with a foreign VPN running alongside). A small MSS did not help.
- The protocol switches have been tested on a server; a disabled Hysteria 2 across a server reboot has not.
- Resistance of the VPN profiles to blocking has not been seriously tested.
- The self-test runs inside the server. Check reachability from your own network with a device.
- The domain and the transport cannot be changed from the panel.
- The website in `site/` is the same in every copy. Add your own texts and photos in `/var/www/vpnpanel-site`:
  an update does not overwrite a modified site.

## Layout

| Path | Contents |
| --- | --- |
| `src/` | The panel, Go without external libraries |
| `site/` | Camouflage website |
| `install.sh`, `update.sh`, `uninstall.sh`, `lib.sh` | Installation and maintenance |
| `vpnpanel` | Prebuilt amd64 binary |
| `CHANGELOG.en.md` | Version history |

Build and test:

```bash
cd src && go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../vpnpanel
```

Settings are stored in a JSON file. Xray v26.11.9, Hysteria v2.14.0, Caddy from Ubuntu.

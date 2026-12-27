<div align="center">

<img src="docs/banner.svg" alt="AirGate" width="100%">

**Lightweight personal Fluent 2 VPN web panel for a single server: multiple protocols on port 443, mobile management, and an ordinary decoy website**

<p>
  <a href="README.md">Русский</a> · <strong>English</strong>
</p>

<p>
  <a href="https://github.com/maratrubinov-creator/AirGate/releases/latest"><img src="https://img.shields.io/github/v/release/maratrubinov-creator/AirGate?style=flat-square&label=release&color=0078d4" alt="Release"></a>
  <a href="https://github.com/maratrubinov-creator/AirGate/actions/workflows/build.yml"><img src="https://img.shields.io/github/actions/workflow/status/maratrubinov-creator/AirGate/build.yml?branch=main&style=flat-square&label=CI" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-zero%20external%20deps-00add8?style=flat-square&logo=go&logoColor=white" alt="Go zero deps">
  <img src="https://img.shields.io/badge/Ubuntu-24.04%20%7C%2026.04-e95420?style=flat-square&logo=ubuntu&logoColor=white" alt="Ubuntu 24.04 | 26.04">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue?style=flat-square" alt="License: MIT"></a>
</p>

<p>
  <a href="#screenshots">Screenshots</a> ·
  <a href="#quick-install">Quick Install</a> ·
  <a href="#architecture">Architecture</a> ·
  <a href="#features">Features</a> ·
  <a href="#telegram-proxy">Telegram Proxy</a> ·
  <a href="#maintenance--commands">Commands</a> ·
  <a href="#security--privileges">Security</a>
</p>

</div>

> **Status:** experimental beta. Server-side self-tests for the VPN profiles pass. The Telegram web proxy works from home and mobile networks in Russia.
>
> **Note:** the panel UI and decoy website are in Russian; the installer supports both Russian and English.

---

## Why AirGate

A single **zero-dependency Go** web panel for managing a personal VPN server: protocols, users, subscriptions, a camouflage website, and live server health — all inside a **Fluent 2** interface (light / dark / high contrast, default and [compact](docs/density.png) density) with full mobile support.

- **Multi-protocol on port 443:** VLESS + XHTTP + REALITY, VLESS + Vision + REALITY, Hysteria 2, VLESS + XHTTP + TLS, and optional AmneziaWG (3.1 or 2.0) — each can be toggled independently.
- **Ordinary website instead of a "VPN here" sign:** Nginx with automatic certbot certificates, a 10-layout static site generator, custom ZIP uploads, and health checks every 5 minutes.
- **Unprivileged & signed:** the panel runs without root and delegates privileged operations to a strict helper; the `vpnpanel` binary is verified against `release.pub`.

---

## Screenshots

[Server performance](docs/performance.png)

[Subscription settings](docs/subscription-options.png)

[Telegram notifications](docs/alerts.png)

[Diagnostics and event log](docs/diagnostics.png)

[Daily usage](docs/usage-days.png)

[User management](docs/directory.png)

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/server.png" alt="Server tab">
      <br><sub><b>Server</b> — CPU/RAM/network graphs & module status</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/users.png" alt="Users list">
      <br><sub><b>Users</b> — protocols, traffic & quick access (<a href="docs/compact.png">compact view</a>)</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/protocols.png" alt="Protocol settings">
      <br><sub><b>Protocols</b> — XHTTP, Vision, Hysteria 2, Salamander & AmneziaWG</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/site.png" alt="Camouflage site generator">
      <br><sub><b>Decoy site</b> — live preview generator, templates & ZIP upload</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="docs/user.png" alt="User page">
      <br><sub><b>User page</b> — QR code, subscription, Clash & <code>vpn://</code></sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/adduser.png" alt="Add user dialog">
      <br><sub><b>New user</b> — name and per-user protocol toggles</sub>
    </td>
  </tr>
</table>

<p align="center">
  <img src="docs/mobile-server.png" alt="Mobile: server load" width="30%">
  <img src="docs/mobile-users.png" alt="Mobile: users" width="30%">
  <img src="docs/mobile-menu.png" alt="Mobile: side menu" width="30%">
</p>

<p align="center">
  <sub>Screenshots show sample data. Also see: <a href="docs/density.png">compact density</a> · <a href="docs/password.png">password change</a> · <a href="docs/summary.png">user summary</a>.</sub>
</p>

---

## Quick Install

Requirements: a clean **Ubuntu 24.04 or 26.04 (amd64)** server and a domain with an A-record pointing to it (no Cloudflare proxy, and no AAAA record unless IPv6 is configured). Ports **TCP 80/443** and **UDP 443** must be free and open in your hosting firewall (along with any extra UDP ports configured in the panel).

**1.** Run the installer. It prompts for language (`ru` / `en`), main domain, and optional components: Hysteria 2, AmneziaWG, Telegram proxy (requires an additional subdomain), and daily backups (off by default). Answer `yes`/`no` (`y`/`n`). Anything skipped can be installed later from the panel.

```bash
sudo apt-get update -qq && sudo DEBIAN_FRONTEND=noninteractive NEEDRESTART_MODE=l apt-get install -y -qq git
git clone https://github.com/maratrubinov-creator/AirGate.git
sudo bash AirGate/install.sh
```

> Save the secret panel URL and admin password printed at the end of installation.

**2.** Open a user in the panel and add the subscription link to **v2rayNG**, **v2rayN**, or **Happ** (append `?clash` for **Clash / Mihomo**). Use a recent client with **Xray-core 26.3.27 or newer**.

---

## Architecture

```mermaid
flowchart LR
  classDef gate fill:#2f66e8,stroke:#2f66e8,color:#fff
  classDef node fill:#e8effd,stroke:#2f66e8,color:#0a1120
  C(["Devices"]) -->|"TCP 443"| X["Xray: VLESS + REALITY"]
  C -->|"UDP 443"| H["Hysteria 2"]
  B(["Browser"]) -->|"TCP 443"| X
  X -->|"no VPN key"| W["Nginx: decoy site & TLS"]
  W -->|"secret path"| P["Go web panel"]
  T(["Telegram"]) -.->|"tg.domain · HTTPS"| W
  W -.->|"web proxy"| TM["telemt"]
  P -.->|"config"| X
  P -.->|"config"| H
  X --> I(("Internet"))
  H --> I
  class X,H,W,TM node
  class P gate
```

---

## Features

Expand Performance on the Server page for 1, 5 and 15 minute load averages, Linux resource pressure, request latency and goroutine count. Missing readings show a dash.

User cards support a subscription title, update interval, pause and delivery expiry. Pausing downloads keeps previously issued keys valid.

Settings → Notifications sends Telegram alerts after two matching checks, including recovery. Delivery is off by default. Keep notify.json private. The settings export excludes this file.

Settings → Diagnostics checks services, disk space, settings, backups and the website. The local log keeps 200 events without form contents, credentials or IP addresses.

The dashboard and user cards show daily traffic, 7- and 30-day totals and peak concurrent connections. This history stores no client addresses.

Users now supports search, filters, sorting, groups, notes and bulk changes. Duplicate a user with fresh credentials from their card. The list shows recent activity and warns seven days before expiry.

| Area | Highlights |
| --- | --- |
| **Protocols** | VLESS + XHTTP + REALITY, VLESS + Vision + REALITY, Hysteria 2 (port hopping, Salamander obfs, speed limits), VLESS + XHTTP + TLS, optional AmneziaWG (3.1 or 2.0); **expert mode** with save, revert, or reset to base configuration |
| **Zero-downtime VLESS** | Adding and enabling users never restarts Xray; restarts happen only when revoking an active user's access or modifying protocol settings |
| **Users & Clients** | Add, rename, disable, delete; per-user protocol toggles (including Telegram proxy); QR codes, subscription URLs, AmneziaVPN `vpn://` keys & `.conf`; **Clash / Mihomo** profile (`?clash`: DNS, auto-select, RU direct, remaining quota); one-click link rotation (optionally with fresh keys) |
| **Quotas & Stats** | Expiration date & monthly traffic quota (auto disable/restore); monthly & lifetime traffic counters; active connections & device list from subscription requests; scriptless user page via `?page` (QR, link, guide, expiry & quota) |
| **Camouflage Site** | Nginx + certbot (auto-renewal; Caddy migration with rollback on check failure); **10-layout** static site generator with live preview; custom ZIP upload & rollback; 5-minute availability and cert health checks; scripts disabled via CSP |
| **Server & Operations** | CPU, RAM, swap, disk, network throughput, and protocol connection graphs (**2 min to 12 hours**, stored in memory); module uptime & memory; version checks and independent updates for modules, OS packages (no auto-rollback), and the panel; inline install progress; 1/2/4 GB swap creation; service restarts; disable VPN while keeping site & panel up |
| **Interface** | **Fluent 2 Design**: light & dark themes (follows system), high contrast, standard & [compact](docs/density.png) density (saved server-side across devices), tabbed Settings & Site sections, mobile layout |

---

## Telegram Proxy

Optional web proxy powered by [telemt](https://github.com/telemt/telemt). Requires an extra subdomain with an A-record pointing to the same server (e.g. `tg.domain`).

```bash
sudo bash ~/AirGate/telegram.sh tg.domain   # enable
sudo bash ~/AirGate/telegram.sh off        # disable
```

While enabled, Nginx listens on TCP `443` and routes by hostname:

| Hostname | Destination |
| --- | --- |
| `tg.domain` | Nginx (HTTPS) → `telemt` (web proxy) |
| everything else | Xray |

The `tg://` link appears on every user's page. Disabling or deleting a user revokes it.

---

## Maintenance & Commands

Update from the UI via **Settings → Check versions → Update panel**. Keys, users, and the admin password are preserved, and failures roll back to the previous version.

Or from the shell:

```bash
git -C ~/AirGate pull && sudo bash ~/AirGate/update.sh
```

<details>
<summary><strong>Command & recovery reference</strong></summary>

<br>

| Task | Command |
| --- | --- |
| Print panel URL | `sudo -u vpnpanel vpnpanel info` |
| Reset forgotten password | `sudo -u vpnpanel vpnpanel passwd && sudo systemctl restart vpnpanel` |
| Settings backups | **Settings → System → Back up now**, or enable daily copies (off by default, keep 3–30). Downloads contain private keys |
| Recovery | Truncated JSON falls back to a validated previous copy. For missing/invalid files, check the service log for a verified copy and confirm in a private terminal: `sudo -u vpnpanel vpnpanel restore /var/lib/vpnpanel/data.json.prev && sudo systemctl restart vpnpanel` (restores previous password and permissions) |
| Migrate to a new server | `sudo bash install.sh vpnpanel-backup.json` |
| Remove everything (panel, modules, settings & backups) | `sudo airgate-uninstall` |

</details>

---

## Security & Privileges

- **Privilege separation:** the panel runs without `root`. Installing Hysteria 2, AmneziaWG, and the Telegram proxy, updates, opening ports, and restarting the web server are handled by a dedicated helper that accepts only an allowlisted set of commands and validates all arguments.
- **Signed binaries:** the prebuilt `vpnpanel` binary is built and signed on the `builds` branch (not `main`). The installer and the **Update panel** button verify the signature against `release.pub`, rejecting foreign or tampered builds.
- **Stealth & CSP:** the panel is served only under a random secret path; the decoy site enforces a strict Content-Security-Policy with no script execution.

---

<details>
<summary><strong>Limitations & not yet verified</strong></summary>

<br>

- Hysteria 2 and the Telegram proxy still restart when their user list changes.
- Connection counts are approximate: VLESS by distinct IPs, Hysteria by client count, AmneziaWG by traffic within the last 45 seconds; Telegram proxies are not counted. Verified on a server that VLESS, Hysteria 2, and AmneziaWG connections show up; current refresh timings have not been measured.
- The device list is built from subscription requests: without an app-supplied ID, identical phones cannot be distinguished. There is no device limit.
- The installer with module selection and `airgate-uninstall` have been run on a server; inline install progress in the protocol row has not.
- If installation stops after settings are created, the password is not shown: remove everything and install again.
- Restoring from a backup file and certificate renewal have not been tested on a live server.
- MTProto Fake TLS is removed from the panel (fails to connect on Russian networks); the code remains in the repo.
- Protocol toggles have been tested on a server; a disabled Hysteria 2 across a server reboot has not.
- Resistance of the VPN profiles to blocking has not been rigorously tested.
- Verified on a server: AmneziaWG, password change, traffic counters, Hysteria 2 obfuscation, site template, and rollback. Not yet tested: connecting externally through a port-hopping range, uploading a custom ZIP, installing Telegram from the panel.
- The AmneziaWG kernel module comes from `ppa:amnezia/ppa`; after a kernel update it rebuilds and may require a reboot.
- The self-test runs inside the server — verify reachability from your own network on a device.
- The panel domain and VLESS port cannot be changed from the UI.
- Migrating from Caddy to Nginx has been dry-run tested only; not yet confirmed on a real server.
- The default decoy site is identical across copies — replace it under the **Site** section (updates do not overwrite a modified site).

</details>

<details>
<summary><strong>Repository layout & development</strong></summary>

<br>

| Path | Purpose |
| --- | --- |
| `src/` | Zero-dependency Go panel: `web.go` (auth & protection), `pages.go` (views), `actions*.go` (tab handlers) |
| `site/`, `ready/`, `sites.sh` | Default camouflage site and three ready-made domain sites |
| `install.sh`, `update.sh`, `uninstall.sh`, `lib.sh` | Installation, updates, and uninstall |
| `release.pub`, `tools/sign.sh` | Public release-signing key and signing script |
| `CHANGELOG.md` / `CHANGELOG.en.md` | Release history (used to automatically populate GitHub *Releases*) |

Run tests:

```bash
cd src && go test ./...
```

Settings are stored in JSON. Bundled component versions: **Xray v26.11.9**, **Hysteria v2.14.0**, **telemt 3.5.17**, plus Nginx and certbot from Ubuntu.

</details>

---

<div align="center">
  <sub><a href="CHANGELOG.en.md">Changelog</a> · <a href="AGENTS.md">Contributor Notes</a> · <a href="LICENSE">MIT License</a></sub>
</div>

# Changelog

[Русский](CHANGELOG.md) · **English**

Changes since 7 December 2026.

## 0.119.1
- The Updates page now shows the current status or an update button with the target version in one column.

## 0.119.0
- Update one component or select Update all in Settings. Review the list before confirming. The panel updates last.

## 0.118.1
- User lists reuse a single action menu and render matching protocol badge sets once per page.
- Parsed version checks are reused until the file changes.

## 0.118.0
- A dot next to Settings indicates available panel, VPN module or system package updates.
- Review release notes and open the GitHub release before confirming an AirGate update.

## 0.117.0
- Removed 30-day history, group and note, duplication and the device list from user cards. Connection and protocols sit side by side on wide screens and stack on phones. Stored data is preserved.

## 0.116.0
- Simplified the Server page by removing the 30-day history and additional performance panel. Core charts remain.
- Removed search, sorting, filters and bulk controls from Users. User cards no longer show the summary, access limits form or subscription settings. Existing limits, subscription policies and keys are preserved.
- Removed Interface and Diagnostics tabs. Standard spacing applies even when compact mode was previously enabled.

## 0.115.0
- Expand Performance on the Server page for 1, 5 and 15 minute load averages, Linux resource pressure, request latency and goroutine count. Missing readings show a dash.

## 0.114.0
- User cards support a subscription title, update interval, pause and delivery expiry. Pausing downloads keeps previously issued keys valid.

## 0.113.0
- Settings → Notifications sends Telegram alerts after two matching checks, including recovery. Delivery is off by default. Keep notify.json private. The settings export excludes this file.

## 0.112.0
- Settings → Diagnostics checks services, disk space, settings, backups and the website. The local log keeps 200 events without form contents, credentials or IP addresses.

## 0.111.0
- The dashboard and user cards show daily traffic, 7- and 30-day totals and peak concurrent connections. This history stores no client addresses.

## 0.110.0
- Users now supports search, filters, sorting, groups, notes and bulk changes. Duplicate a user with fresh credentials from their card. The list shows recent activity and warns seven days before expiry.

## 0.109.0
- Manual backups no longer block the panel. The previous copy is validated. Recovery of a missing file or invalid settings in readable JSON requires owner confirmation on the server.
- Settings are staged before service configuration changes. Pending helper requests cannot be overwritten.
- Switches track their own results, Clash links refresh with profiles, and stale monitoring data is flagged.
- Fixed the summary grid, added persistent password labels and rejected blank names. Updates now support three-part versions.

## 0.108
- The user list shares rename and delete dialogs across rows and updates only changed connection states.
- Charts reuse calculations until the next sample. The panel skips rendering unchanged data and cancels outdated requests when selecting a different period.

## 0.107
- User cards load QR codes when visible. Failed requests can be retried, and a full page with codes is available without JavaScript.
- Switching profiles fetches only the connection sections and preserves expanded panels.

## 0.106
- Rendering pages and checking installed versions no longer hold the shared panel lock throughout the response.
- Tabs load only the data they need. Service state comes from background monitoring and can lag by about 10 seconds.
- Counting devices in the user list no longer sorts them.

## 0.105
- The panel now uses Fluent 2 styling. The user list shows the number of users, current connections and monthly traffic.
- Settings → Interface now offers compact mode. Standard spacing remains the default, including after an upgrade. The server saves the preference for all devices. Refresh open pages to see the change. No VPN restart is needed.

## 0.104
- The updates table and the "Update packages" button now display and track `certbot` alongside `nginx` (and the confirmation dialog no longer mentions Caddy).
- Installing and updating `telemt` now uses the static `musl` build (independent of system `glibc`), and `telemt` updates now verify port `18080` and the `nginx` response with automatic rollback on failure.
- System package updates now refresh the cached version list even if self-test fails.
## 0.103
- Fixed updating Xray from the panel (Settings → Update modules, including upgrading to Xray 26.12.22): the new Xray binary is now tested without opening the live error log, and real config errors are printed to the task log.
- Rotated the release signing key (`release.pub`) and moved building and signing of the `builds` branch to GitHub Actions. Servers already running 0.102 or older need a one-time update of `/usr/local/lib/vpnpanel/release.pub` before updating from the panel.
## 0.102
- The "Repository access" block is gone: the repository is public, so no key is needed for updates. Checking versions and "Update panel" work on a clean server without setup.
## 0.101
- The project is now open source: the code and releases live in the public AirGate repository (AGPL-3.0 licence). The "Update panel" button takes updates from there by itself, so the repository access key is no longer needed.
## 0.100
- Clash / Mihomo profile improved: its own DNS (DoH), Russian sites direct, automatic choice of the fastest protocol, profile name, update interval, traffic left and expiry shown in the app. A hint about "?clash" on the user page; Sparkle and FlClash are detected automatically.
## 0.99
- Clash / Mihomo support: the user page has a link with a QR code that returns a YAML profile (VLESS Vision and Hysteria 2). Clash, Mihomo, Stash and Verge clients get it from the normal subscription link too.
## 0.98
- The panel animations and transitions no longer depend on the system "reduce motion" setting.
## 0.97
- Version check: the log now records the time of each request (system packages, modules, panel repository) so a slow step is visible; the waiting limits are shorter (packages 30 s, repository 60 s).
## 0.96
- The "Checking versions" spinner and the progress bar move again when Windows animations are turned off: the reduced-motion setting now turns off only transitions, not the activity indicators.
## 0.95
- The "users enabled" card on the Server tab: "2 of 2" no longer wraps onto two lines.
## 0.94
- Font sizes follow the Fluent 2 type ramp (12, 14, 16, 20, 24 and 32 px) instead of 23 different ones; the smallest captions are a little larger.
## 0.93
- Fluent 2 styling: dark theme (follows the system setting), high-contrast mode, reduced-motion support, a pressed state for buttons, a double focus ring.
- The online, warning and accent colours are darkened to readable contrast (at least 4.5:1).
## 0.92
- The installer finds the repository access key (`~/.ssh/vpnpanel`) itself when it fetches the signed build; before, a fresh install stopped at this step. The clone instructions now set the key for the repository.
## 0.91
- Updates are signed: the "Update panel" button and the installer check the release signature and the file checksum, and a foreign or altered build is rejected. The built panel file is no longer kept in the main branch (it lives in the builds branch), so the repository stops growing.
- On a new server the installer takes the signed build from the builds branch of the same repository.
## 0.90
- AmneziaWG: the connection is now named "subdomain_user name" (for example vpn_phone), so the app shows which server it belongs to. Both the vpn:// key and the .conf file use it.
## 0.89
- User page: buttons sit beside each QR code, the two AmneziaWG QR codes are side by side.
## 0.88
- User page: AmneziaWG config and AmneziaVPN key in one block, two QR codes side by side, each with copy and download buttons.
- The "Access and limits" block is aligned.
## 0.87
- AmneziaWG: a user gets a `vpn://` text key for the AmneziaVPN application. The connection name in it is the user name. The `.conf` file is now named after the user, which is the name the application shows. The key follows descriptions of the format and has not been tried in the application: if it does not fit, use the file or the QR code.
## 0.86
- Daily copies of the settings are off by default now. The installer asks whether to turn them on (default: no). They can be turned on later in Settings → System. If you relied on the old default, turn them on again.
## 0.85
- The settings copies block in Settings → System is one card now: the checkbox, the number of copies on one line, the buttons Save, Make now and Download latest side by side, deletion on its own line.
## 0.84
- Settings copies are configurable: turn the daily copy on or off, choose how many to keep (3, 7, 14, 30), make one at once and delete all copies from the server (Settings → System).
## 0.83
- Fixed a bug of 0.78: the version check did not see the new panel version ("—") and the panel update button got no files. If you run 0.78–0.82, update on the server: `git pull && sudo bash update.sh`.
## 0.82
- A page for the user: the subscription link with `?page` opens a page with a QR code, the link, a short guide, the expiry and the quota. It can be sent to a person instead of the bare subscription. Apps still get the plain subscription.
## 0.81
- A user can get a last day of access and a monthly traffic quota. The panel switches the user off when a limit is passed and back on when it holds again (a new month, a new date). Users switched off by hand are left alone.
- If the server has no swap, Settings → System can create it (1, 2 or 4 GB). The button needs the helper updated: run the panel update.
## 0.80
- Sign-in is locked per address: five wrong passwords close it for that address only. A flood from everywhere makes strangers wait a minute.
- The panel saves a copy of the settings daily and keeps seven; the newest can be downloaded in Settings → System.
## 0.79
- Hysteria from a file next to the script is checked against its sum and downloaded again on a mismatch.
- The file of known browsers is guarded against simultaneous writes: two sign-ins at once no longer lose a mark.
## 0.78
- "Check versions" is faster: the requests run at the same time, each has a time limit, and the panel repository is no longer downloaded whole with the built binary.

## 0.77
- Information rows are taller and even: modules, server facts, versions, protocols on the user page.

## 0.76
- XHTTP + TLS connections are counted by the real client addresses: several devices of one user no longer look like one.

## 0.75
- Strangers' wrong passwords no longer lock you out: a browser you have signed in from can sign in during the lock (the password is still needed).
- The cover website runs no scripts: it shares the address with the panel.
- When an installation stops after the settings are made, the panel address and password are still shown.
- A failed update also brings back the previous helpers, services and Hysteria.
- Hysteria and telemt of the pinned versions are checked against a checksum kept in the panel.
- Uninstalling also removes the xray system user.

## 0.74
- A dropped SSH session no longer leaves an update half done: it runs to the end and its output is kept in a log next to the copy. Ctrl-C and a stopped service bring the previous version back.
- Nginx is restarted by itself after a crash.

## 0.73
- The address `/s` without the slash answers with the ordinary 404 page: Nginx used to redirect it to the hidden subscription section.
- When an update fails, the previous ready-site scripts come back too.

## 0.72
- Caddy is removed from the project: there is one web server now, Nginx with certbot (Let’s Encrypt) certificates.
- A server running Caddy moves to Nginx by itself during the update: certificates are issued while Caddy still serves, then the sites and the panel are checked. On failure Caddy and the previous version come back. Addresses and links do not change.
- The web server switch and the installer question are gone, the section is called «Сайт» again.
- On a phone the module notes are no longer cut off: they sit on their own line under the name.

## 0.71
- List rows have the same height on every tab, and so do table lines, buttons and fields.
- Users: on a wide screen the protocols stand beside the name, so a row is lower.
- Server: the Modules and Server cards are more compact and of one height, with the column names in the title line.
- Server: the gap between the speed and connection graphs is the same as between the other cards.

## 0.70
Fixes from the audit of 0.69.
- The panel is built with Go 1.27.5.
- A login form sent slowly no longer holds up other requests, subscriptions included.
- A task that was interrupted (reboot, time limit) no longer leaves the buttons busy for good.
- If turning the Telegram proxy off fails, everything is restored and the panel is started again.
- `/root` keeps three copies of each kind, and uninstalling removes them all.
- After the Hysteria 2 or AmneziaWG port is changed, the previous one is closed in the firewall. Ports changed before this version have to be closed once by hand.
- The browser now opens the panel's domain over HTTPS only (HSTS).
- The Xray log is rotated by size, and the page shows `<IP>` instead of addresses.
- Downloaded Hysteria, Xray and telemt report their version without root rights.

## 0.69
- The side panel and the cards are white on a grey-blue background, so the blocks stand out better.
- Protocol and engine names (Xray, Hysteria 2, AmneziaWG, Telegram, Caddy, Nginx) now have icons in front.

## 0.68
- Users: the Add button opens a window with the name and the choice of protocols, with “all on” and “all off”.

## 0.67
- A fresh installation asks for the web server: Caddy (default) or Nginx. If Nginx does not start, Caddy stays.
- Installer questions take only yes or no (y or n) in both languages.

## 0.66
- Less empty space: content uses the screen width, the protocol table and the settings and site tabs are wider. Generator, password, SSL and System use columns.
- Phone: profiles in the user list flow in rows, cards on the Server page are lower.

## 0.65
- User page: on a wide screen connections, devices and traffic sit beside the subscription, with the device list below them.

## 0.64
- The “Site” section is now “Web server and site”, split into tabs: web server, generator, own site, rollback, SSL certificates.
- Web server switching moved there from Settings. The card shows which server is selected and whether it runs, the progress of a switch and its result with the log.

## 0.63
- Fixed: after switching to Nginx the panel still showed Caddy and did not offer to switch back. Updating repairs this.

## 0.62
- Nginx can replace Caddy: switch it in the settings, on the services tab. Packages, certificates (certbot) and settings are set up by themselves; sites, panel, subscriptions and links stay the same.
- If a site, the panel or a profile does not answer after the switch, the previous web server comes back.

## 0.61
- The settings are split into tabs: updates, services, expert, password and system.
- Expert mode is switched on and undone on the expert tab; the finer settings stay on the protocols tab.

## 0.60
- Protocols tab: expert mode with finer settings of XHTTP, Vision, XHTTP + TLS, Hysteria 2 and AmneziaWG.
- «Undo all changes» returns the protocol settings to what they were on entering the mode; «Base configuration» drops the expert settings.
- Update the subscription on devices after changing padding, streams, ALPN or mode; add the configuration again after AmneziaWG changes.

## 0.59
- Protocols tab: the type (TCP or UDP) and the port have their own columns.
- The «reserve» note is gone from VLESS + XHTTP + TLS everywhere; apps rename the profile on the next subscription update.

## 0.58
- Time zone setting. The last connection is no longer labelled UTC when it is local time.
- Server tab: averages, peaks and the panel thread count are back; the swap card is always shown.

## 0.57
- The web code is split by tab; every button is listed in one table.
- A failed key rotation, fingerprint or password change is reported on its own tab.

## 0.56
- The installer wipes the final screen with `clear`.

## 0.55
- After a successful installation the screen is wiped: the panel address, then the password.
- The installer says so when it does not understand an answer.

## 0.54
- The installer sets up telemt 3.5.17.
- README updated: repository access for the panel, install progress, full removal.

## 0.53
- `sudo airgate-uninstall` removes the panel with all components, settings, certificates and copies.

## 0.52
- Installing Hysteria 2, AmneziaWG or the Telegram proxy from the panel is shown in the row of the protocol: stage, download and progress.

## 0.51
- The installer asks what to install right away: Hysteria 2, AmneziaWG, the Telegram proxy. Anything skipped can be added in the panel.
- The panel address and password are shown once, at the end of the installation, on a cleared screen.
- Updating no longer installs Hysteria where it was skipped.

## 0.50
- "Change VLESS keys" now cuts off old reserve profile links too. Existing links keep working until the keys are changed.
- The Xray installer comes from one pinned commit and is checked against its checksum.

## 0.49
- The Server tab fits on one screen: the average/peak captions and the panel thread count are gone, and the swap card is hidden when there is no swap.

## 0.48
- A reserve profile, VLESS + XHTTP + TLS with the real certificate, in case REALITY stops getting through.

## 0.47
- MTProto Fake TLS is removed from the panel and the installer and is switched off by the update. The code stays in the project. The Telegram proxy needs one domain.

## 0.46
- MTProto Fake TLS is folded into "shelved protocols" and starts switched off when the proxies are installed. The web proxy is the Telegram proxy to use.

## 0.45
- The installer language can be chosen: Russian or English. The panel itself is still Russian only.

## 0.44
- The installer asks for the domains: the main one and, optionally, two for the Telegram proxies, which it then turns on.

## 0.43
- The Server tab warns when the site of a name does not open, answers with an error, its certificate is not renewed, or the Telegram proxy has no TLS profile.

## 0.42
- The VLESS profiles are no longer called main and fallback.

## 0.41
- The “add user” field moved above the list.

## 0.40
- New name, AirGate, with a new emblem.
- The former light colours are back. The Protoka and dark themes are removed for now.
- The panel now follows Fluent Design.

## 0.39
- A third theme, “Protoka”, in the brand colours, between light and dark.

## 0.38
- The panel is now called Protoka, with an emblem and a tab icon. The sign-in page stays nameless.

## 0.37
- Material 3 look: colours, buttons, switches, dialogs, navigation drawer.
- Tab headings are gone: the drawer already shows where you are.

## 0.36
- Three ready-made sites and a `sites.sh` script that gives every domain its own.

## 0.35
- Site generator: 10 layouts, 6 kinds of drawings; palette, fonts, class and file names are new every time.
- Preview and “another variant” before publishing. The site has no scripts and asks search engines to stay away.

## 0.34
- Updating or restarting the panel no longer asks for the password again: the sign-in lasts its usual 12 hours.

## 0.33
- Protocols are shown as a list.
- The task and its log are shown in the side panel on every tab.

## 0.32
- The panel is built with Go 1.27.4 instead of the unsupported 1.24.
- GitHub builds it after the tests and checks that the binary matches the sources.

## 0.31
- Rolling back a failed update no longer writes through links planted in the panel's folder.
- Only the three latest backups of earlier versions, which hold keys, are kept; older ones are removed on update.
- Settings are written to disk more safely; if the file is damaged, the copy made before the last change is used.

## 0.30
- New version numbering: 0.*. The former betas 1–29 are now 0.1–0.29.

## 0.29
- Version checks, updates and restarts run under an overlay with a spinner, the current step and the outcome.
- The result of an earlier task is no longer shown in place of the one just started.

## 0.28
- Settings now explain under the Restart and VPN off buttons what each of them does.

## 0.27
- The version check finds Hysteria 2 again: the project moved to HyNetworks/hysteria. Renamed repositories no longer break the check.

## 0.26
- In Settings: version check for Xray, Hysteria 2, telemt, Caddy, nginx and the panel; separate buttons to update the modules, the system packages and the panel itself.
- The panel updates from the repository with a read-only key created on the server.
- Buttons to restart the services and to switch the VPN off. The website and the panel stay reachable while it is off.
- update.sh no longer takes back modules updated from the panel.

## 0.25
- The Server tab shows our modules: Xray, Hysteria 2, AmneziaWG, Telegram proxy, web server and panel, with state, uptime and memory.
- The connections graph now shows VPN connections per protocol; server-wide TCP and UDP remain as numbers.
- Blocks follow one grid, and graphs and captions in neighbouring cards sit at the same height.

## 0.24
- Server tab: CPU, memory, swap and disk cards with graphs, network speed, connections, uptime, panel details and server addresses.
- Each graph has its own period, 2 minutes to 12 hours. Values refresh every 2 seconds.
- Server addresses stay hidden until the eye icon is pressed.

## 0.23
- Xray users are added and removed without a restart. Revoking access from a connected user still restarts Xray to drop their connections.
- The Xray API is open to the panel and root only.
- New subscription link, optionally with new keys.
- Subscription and profiles in one block; rename next to the name and in the list menu; deletion confirmed in a popup.
- Update: `update.sh` is enough.

## 0.22
- Links and configurations are no longer shown as text: icons next to the QR code copy the link, copy the QR picture and download it; AmneziaWG also has a .conf download.
- Update: `update.sh` is enough.

## 0.21
- User page: protocols and profiles are merged; the link and QR code open under each switch.
- Protocols on the left (on top on a phone), the subscription on the right.
- Update: `update.sh` is enough.

## 0.20
- Fixed centring on wide screens: the sign-in page and the panel content; removed the needless scrollbar on sign-in.
- The add-user form is as wide as the list.
- Update: `update.sh` is enough.

## 0.19
- Switches move at once and are applied in the background; several quick clicks cause one restart.
- Consistent protocol names: in the panel, in the self-test and in apps after a subscription refresh.
- New sign-in page with a show-password option.
- Light theme: a light sidebar slightly darker than the content; higher text contrast in both themes.
- Update: `update.sh` is enough.

## 0.18
- Online status updates on the pages by itself, every 5 seconds.
- AmneziaWG: a connection shows within about 30 seconds, a disconnect within about a minute (was up to 3.5 minutes).
- Update: `update.sh` is enough.

## 0.17
- "Devices" are now "Users".
- Each user has their own protocol switches.
- Accounting: who is online and which devices have downloaded the subscription.
- New design: light and dark themes, a dark sidebar, switches instead of buttons.
- Update: `update.sh` is enough.

## 0.16
- Each protocol's settings open in a popup from its ⚙ button.
- Fixed: the side menu scrolled away; blocks on the Site tab touched.

## 0.15
- AmneziaWG (kernel module): install from the panel, protocol 3.1 or 2.0, config and QR on the device page, traffic accounting.
- Update: `update.sh` is enough.

## 0.14
- Site tab: three templates with your own texts, upload your own site as a ZIP, roll back.
- Certificate status and web server restart from the panel.

## 0.13
- VLESS settings: XHTTP path, mode and connection count.
- Hysteria 2 settings: port, port hopping, Salamander obfuscation, speed limits.
- Telegram proxies are installed and removed from the panel.
- A root helper accepts only a fixed set of commands from the panel.

## 0.12
- Change the panel password in settings; other sessions are signed out.
- Per-device traffic: this month and total (VLESS and Hysteria 2).

## 0.11
- Protocols tab: each protocol can be switched off and on. A disabled one leaves the subscription; the website and panel keep working.
- A disabled Hysteria 2 does not occupy UDP 443.
- Xray restarts only when its config really changes.
- New screenshots; project description in Russian and English.
- Update: `update.sh` is enough.

## 0.10
- Web proxy: nginx terminates HTTPS, telemt receives the real client address.
- telemt 3.5.16.
- Update: first `telegram.sh off`, then `update.sh`, then `telegram.sh` again.

## 0.9
- Telegram proxies (telemt 3.5.17): web proxy and MTProto Fake TLS on port 443
  (`telegram.sh`, not yet tested on a server).
- Tabs: Server, Protocols, Devices, Settings.
- Fixed: enabling the proxies with Caddy 2.6 from Ubuntu.
- Fixed: the script waits for telemt to open its ports.

## 0.8
- Side menu instead of tabs (opened with ☰ on a phone).
- The interface uses the full screen width.

## 0.7
- Tabs: Devices, Server, Settings.
- Theme choice moved to a drop-down menu at the top.

## 0.6
- Device renaming (without a VPN restart).
- CPU core count in the load block.
- Themes: Auto, Light, Dark, Black, Ocean, Forest, Sunset.

## 0.5
- Two-column layout on wide screens.
- New repository presentation.

## 0.4
- Server load: CPU, RAM, disk, network.

## 0.3
- Hysteria 2 on the official server (UDP 443).
- New panel interface, copy buttons.

## 0.2
- Both VLESS profiles on port 443.
- A full camouflage website.
- In-place update with rollback (`update.sh`).

## 0.1
- Devices, QR codes, subscription, settings export, installer.

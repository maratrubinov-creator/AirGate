package main

// A page for the person who uses the VPN: opened with the subscription link and
// "?page". It shows what that link already gives (the subscription itself) in a
// form to scan or copy, and how to use it. No scripts, nothing about the server.

import (
	"bytes"
	"html/template"
	"strconv"
	"time"
)

var userPageTmpl = template.Must(template.New("u").Parse(`<!doctype html>
<html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex"><title>{{.Name}}</title>
<style>
body{font:16px/1.5 system-ui,sans-serif;margin:0;background:#f3f4f6;color:#1f2933}
main{max-width:30rem;margin:0 auto;padding:1.25rem}
.card{background:#fff;border-radius:.75rem;padding:1rem;margin:.75rem 0;box-shadow:0 1px 2px #0001}
h1{font-size:1.4rem;margin:.5rem 0}h2{font-size:1.05rem;margin:0 0 .5rem}
.qr{width:14rem;max-width:100%;margin:0 auto}.qr svg{width:100%;height:auto;display:block}
code{display:block;word-break:break-all;background:#f3f4f6;padding:.5rem;border-radius:.5rem;font-size:.85rem;user-select:all}
.muted{color:#617080;font-size:.9rem}.warn{background:#fff4e5}
ol{padding-left:1.2rem;margin:.25rem 0}
</style></head><body><main>
<h1>{{.Name}}</h1>
{{if .Paused}}<div class="card warn">VPN временно выключен владельцем. Профили в приложении остаются, они заработают сами.</div>{{end}}
<div class="card"><h2>Подключение</h2>
<div class="qr">{{.QR}}</div>
<p class="muted">Откройте приложение с поддержкой VLESS и Hysteria 2 (например Hiddify, Streisand, v2rayNG, v2rayN, Clash Verge или Mihomo), выберите «Добавить подписку» и отсканируйте код. Или скопируйте ссылку (в Clash и Mihomo добавьте в конце «?clash»; в таком профиле только VLESS Vision и Hysteria 2):</p>
<code>{{.Link}}</code></div>
<div class="card"><h2>Как это сделать</h2>
<ol><li>Установите приложение для своего устройства.</li><li>Добавьте подписку по коду или ссылке выше.</li><li>Обновите подписку и выберите любой профиль. Если один не работает, попробуйте другой.</li></ol></div>
{{if .Facts}}<div class="card"><h2>Ваш доступ</h2>{{range .Facts}}<div class="muted">{{.}}</div>{{end}}</div>{{end}}
<p class="muted">Не показывайте эту страницу и ссылку другим: по ней подключаются от вашего имени.</p>
</main></body></html>`))

// subscriberPage is the page of one user.
func (s *server) subscriberPage(x Device, now time.Time) string {
	link := "https://" + s.data.Domain + "/s/" + x.Token
	var facts []string
	if x.SubUntil != "" {
		facts = append(facts, "Загрузка подписки до "+x.SubUntil)
	}
	if x.Expires != "" {
		facts = append(facts, "Доступ до "+x.Expires)
	}
	if x.QuotaGB > 0 {
		u := s.traffic.get(x.ID, now)
		facts = append(facts, "Трафик за месяц: "+size(u.MonthUp+u.MonthDown)+" из "+strconv.Itoa(x.QuotaGB)+" ГБ")
	}
	var b bytes.Buffer
	userPageTmpl.Execute(&b, map[string]any{"Name": x.Name, "QR": qr(link), "Link": link, "Paused": s.data.Paused, "Facts": facts})
	return b.String()
}

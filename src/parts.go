package main

// The settings and the site are split into tabs of their own.

import (
	"net/http"
	"path"
	"slices"
)

// The first one is shown when none is asked for.
var settingsParts = []tabInfo{{"updates", "Обновления"}, {"density", "Интерфейс"}, {"services", "Службы"}, {"expert", "Эксперт"}, {"password", "Пароль"}, {"system", "Система"}, {"diagnostics", "Диагностика"}, {"alerts", "Уведомления"}}

var siteParts = []tabInfo{{"generator", "Генератор"}, {"upload", "Свой сайт"}, {"restore", "Откат"}, {"certs", "SSL"}}

// partsOf lists the tabs inside a tab of the panel; most have none.
func partsOf(tab string) []tabInfo {
	return map[string][]tabInfo{"settings": settingsParts, "site": siteParts}[tab]
}

// partOfAction is the tab inside a tab that holds the button of an action.
func partOfAction(action string, r *http.Request) string {
	switch {
	case action == "alerts":
		return "alerts"
	case action == "vpn" || action == "maintain" && r.PostFormValue("do") == "restart":
		return "services"
	case action == "density" || action == "expert" || action == "password":
		return action
	case action == "timezone" || action == "swap" || action == "export" || action == "exportlast" || action == "backupset" || action == "backupnow" || action == "backupdel":
		return "system"
	case action == "maintain":
		return "updates"
	case action == "sitebuild":
		return "generator"
	case action == "siteupload":
		return "upload"
	case action == "siterestore":
		return "restore"
	case action == "restartweb":
		return "certs"
	}
	return ""
}

// partOf is the tab inside a tab to show: the one asked for, or, when a button
// has failed, the one with that button. The first one is shown otherwise.
func partOf(tab string, r *http.Request) string {
	parts := partsOf(tab)
	if parts == nil {
		return ""
	}
	want := r.URL.Query().Get("part")
	switch {
	case r.Method == http.MethodPost:
		want = partOfAction(path.Base(r.URL.Path), r)
	case tab == "settings" && r.URL.Query().Has("changed"):
		want = "password"
	}
	if slices.ContainsFunc(parts, func(t tabInfo) bool { return t.ID == want }) {
		return want
	}
	return parts[0].ID
}

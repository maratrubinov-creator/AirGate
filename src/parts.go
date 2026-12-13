package main

// The settings are split into tabs of their own.

import (
	"net/http"
	"path"
	"slices"
)

// The first one is shown when none is asked for.
var settingsParts = []tabInfo{{"updates", "Обновления"}, {"services", "Службы"}, {"expert", "Эксперт"}, {"password", "Пароль"}, {"system", "Система"}}

// partOfAction is the settings tab that holds the button of an action.
func partOfAction(action string, r *http.Request) string {
	switch {
	case action == "vpn" || action == "webserver" || action == "maintain" && r.PostFormValue("do") == "restart":
		return "services"
	case action == "expert" || action == "password":
		return action
	case action == "timezone" || action == "export":
		return "system"
	}
	return "updates"
}

// settingsPart is the tab to show: the one asked for, or, when a button has
// failed, the one with that button.
func settingsPart(r *http.Request) string {
	if r.Method == http.MethodPost {
		return partOfAction(path.Base(r.URL.Path), r)
	}
	q := r.URL.Query()
	if q.Has("changed") {
		return "password"
	}
	if part := q.Get("part"); slices.ContainsFunc(settingsParts, func(t tabInfo) bool { return t.ID == part }) {
		return part
	}
	return settingsParts[0].ID
}

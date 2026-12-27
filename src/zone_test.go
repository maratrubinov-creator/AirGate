package main

import (
	"testing"
	"time"
)

func TestTimeZone(t *testing.T) {
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	d := NewData("example.org", "pw")
	choices := d.zoneChoices(at)
	if len(choices) != len(zones)+1 || !choices[0].On {
		t.Fatal("every zone of the list must load", len(choices))
	}
	d.TimeZone = "Asia/Yekaterinburg"
	if got := at.In(d.zone()).Format("15:04") + " " + offset(at.In(d.zone())); got != "17:00 UTC+5" {
		t.Fatal(got)
	}
	events := &eventBook{items: []panelEvent{{At: at}}}
	if got := events.list(d.zone())[0].At.Format("02.01 15:04"); got != "09.12 17:00" {
		t.Fatal(got)
	}
}

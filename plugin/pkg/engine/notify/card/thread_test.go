package card

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestNoReplyForCardsFromBeforeReplies(t *testing.T) {
	if _, _, ok := PhaseLine(Payload{Alerts: []Alert{alert("resolved", "Unhealthy")}}, "", "", time.Time{}, time.Now()); ok {
		t.Error("a card without a known phase got a reply")
	}
}

func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		20 * time.Second: "less than a minute", 45 * time.Minute: "45 min", 2 * time.Hour: "2 h",
		125 * time.Minute: "2 h 5 min", 76 * time.Hour: "3 d 4 h",
	} {
		if got := duration(d); got != want {
			t.Errorf("duration(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestMutedLineIsPlainText(t *testing.T) {
	p := Payload{Alerts: []Alert{alert("firing", "Unhealthy")}}
	b, _ := json.Marshal(AdaptiveMessage(Notice{Payload: p, Mute: &Muted{By: "a_b", Reason: "*fix* {{DATE(x)}}"}}))
	if s := string(b); !strings.Contains(s, `by a\\_b: \\*fix\\* \\{\\{DATE\\(x\\)\\}\\}`) {
		t.Errorf("muted line not escaped:\n%s", s)
	}
}

func TestMaintenanceLineIsNotAMute(t *testing.T) {
	p := Payload{Alerts: []Alert{alert("firing", "Unhealthy")}}
	end := time.Date(2026, 10, 22, 14, 0, 0, 0, time.UTC)
	b, _ := json.Marshal(AdaptiveMessage(Notice{Payload: p, Mute: &Muted{Until: end, By: "admin", Name: "Database upgrade", Reason: "*DB* upgrade", Maintenance: true}}))
	s := string(b)
	for _, want := range []string{`"text":"Maintenance Database upgrade: \\*DB\\* upgrade, until {{DATE(2026-10-22T14:00:00Z, SHORT)}} {{TIME(2026-10-22T14:00:00Z)}}"`, `"name":"CalendarClock"`} {
		if !strings.Contains(s, want) {
			t.Errorf("card lacks %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, "Unmute") || strings.Contains(s, "Muted") || strings.Contains(s, "by admin") {
		t.Errorf("a maintenance window shows as a mute:\n%s", s)
	}
}

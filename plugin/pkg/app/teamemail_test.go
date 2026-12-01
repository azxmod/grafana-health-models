package app

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/features/teamsettings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/email"
	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/access/accesstest"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/settings"
)

func TestParseConnectionsReadsTheSMTPSettings(t *testing.T) {
	c := settings.Parse([]byte(`{"smtpHost":" mail.example.com ","smtpPort":"2525","smtpFrom":"a@example.com","smtpFromName":"Health","smtpUser":"u","smtpTls":"STARTTLS"}`),
		map[string]string{"smtpPassword": "pw"})
	want := email.Settings{Host: "mail.example.com", Port: 2525, From: "a@example.com", FromName: "Health", User: "u", Password: "pw", TLS: "starttls"}
	if c.SMTP != want || c.SMTPErr != nil {
		t.Errorf("%+v (%v), want %+v", c.SMTP, c.SMTPErr, want)
	}
	if c := settings.Parse([]byte(`{"smtpHost":"h","smtpFrom":"a@b","smtpPort":70000}`), nil); c.SMTPErr == nil {
		t.Error("a port out of range was accepted")
	}
	for _, from := range []string{"not an address", "Health <a@b.com>", "a@"} {
		if c := settings.Parse([]byte(`{"smtpHost":"h","smtpFrom":"`+from+`"}`), nil); c.SMTPErr == nil {
			t.Errorf("the sender %q was accepted", from)
		}
	}
	if c := settings.Parse([]byte(`{"smtpHost":"h","smtpFrom":"a@b","smtpTls":"ssl"}`), nil); c.SMTPErr == nil {
		t.Error("an unknown TLS mode was accepted")
	}
	if c := settings.Parse([]byte(`{"smtpHost":"","smtpPort":"","smtpTls":"-"}`), nil); c.SMTP.Configured() || c.SMTPErr != nil {
		t.Errorf("empty settings: %+v %v", c.SMTP, c.SMTPErr)
	}
}

func TestChannelsHaveEmailOnlyWithSettings(t *testing.T) {
	if _, ok := channels(settings.Connections{})[card.KindEmail]; ok {
		t.Error("email without SMTP settings")
	}
	if _, ok := channels(settings.Connections{SMTP: email.Settings{Host: "h", From: "a@b"}})[card.KindEmail]; !ok {
		t.Error("no email channel with SMTP settings")
	}
	if _, ok := channels(settings.Connections{SMTP: email.Settings{Host: "h", From: "a@b"}, SMTPErr: context.Canceled})[card.KindEmail]; ok {
		t.Error("an email channel with refused settings")
	}
}

// An email address is a destination of its own, next to a channel, and alone it is enough to receive.
func TestEmailIsATargetNextToTheChannel(t *testing.T) {
	off := false
	ops := operations.Ops{Teams: map[string]operations.Team{
		"1": {Channel: "19:a@thread.tacv2", Email: []string{"a@x.com", "b@x.com"}, EmailMembers: &off},
		"2": {Email: []string{"c@x.com"}, EmailMembers: &off},
		"3": {DefaultModels: []string{"custom/shop"}}}}
	n := ops.ForNotifier()
	if len(n.Teams) != 2 || n.Teams[0].Targets[card.KindTeams] == "" || n.Teams[0].Targets[card.KindEmail] != "a@x.com, b@x.com" ||
		n.Teams[1].Targets[card.KindEmail] != "c@x.com" || n.Teams[1].Targets[card.KindTeams] != "" {
		t.Errorf("notifier's teams: %+v", n.Teams)
	}
}

// smtpSink takes every message and remembers the recipients.
func smtpSink(t *testing.T) (settings string, rcpt func() []string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var mu sync.Mutex
	var got []string
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				r := bufio.NewReader(c)
				say := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
				say("220 sink")
				for {
					l, err := r.ReadString('\n')
					if err != nil {
						return
					}
					switch u := strings.ToUpper(strings.TrimSpace(l)); {
					case strings.HasPrefix(u, "RCPT TO:"):
						mu.Lock()
						got = append(got, strings.Trim(strings.TrimSpace(l)[len("RCPT TO:"):], "<> "))
						mu.Unlock()
						say("250 ok")
					case u == "DATA":
						say("354 go on")
						for {
							d, err := r.ReadString('\n')
							if err != nil || d == ".\r\n" {
								break
							}
						}
						say("250 queued")
					case u == "QUIT":
						say("221 bye")
						return
					default:
						say("250 ok")
					}
				}
			}()
		}
	}()
	return ln.Addr().String(), func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), got...) }
}

// The team's admin saves addresses (a stale save is refused), and sends a test email to them, which is the team's
// email delivery; a member can't, and without SMTP settings or addresses there is nothing to send.
func TestTeamEmailSaveAndTest(t *testing.T) {
	addr, rcpt := smtpSink(t)
	host, port, _ := net.SplitHostPort(addr)
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	jsonData, _ := json.Marshal(map[string]any{"smtpHost": host, "smtpPort": port, "smtpFrom": "health@example.com", "smtpTls": "none",
		"database": map[string]string{"sqlitePath": filepath.Join(t.TempDir(), db.SQLiteFile)}})
	inst, err := NewApp(context.Background(), backend.AppInstanceSettings{JSONData: jsonData, DecryptedSecureJSONData: map[string]string{"stateEncryptionKey": testKey}})
	if err != nil {
		t.Fatal(err)
	}
	a := inst.(*App)
	defer a.Dispose()
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	call := func(method, path, login, role, body string, h http.HandlerFunc) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.SetPathValue("id", "1")
		w := httptest.NewRecorder()
		h(w, as(r, login, role))
		return w
	}
	test := func(login, role string) *httptest.ResponseRecorder {
		return call(http.MethodPost, "/teams/1/test?kind=email", login, role, "", a.teams.HandleTest)
	}
	if w := test("alice", "Viewer"); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "no email address") {
		t.Errorf("no address yet: %d %s", w.Code, w.Body)
	}
	if w := call(http.MethodPut, "/teams/1", "alice", "Viewer", `{"email":["not an address"]}`, a.teams.HandlePut); w.Code != http.StatusBadRequest {
		t.Errorf("a bad address: %d %s", w.Code, w.Body)
	}
	w := call(http.MethodPut, "/teams/1", "alice", "Viewer", `{"email":[" a@x.com ","b@x.com"],"expect":{"email":[]}}`, a.teams.HandlePut)
	var rep teamsettings.Reply
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	if w.Code != http.StatusOK || rep.Settings == nil || strings.Join(rep.Settings.Email, "|") != "a@x.com|b@x.com" ||
		rep.Settings.LastChange == nil || rep.Settings.LastChange.What != "email addresses" {
		t.Fatalf("saving the addresses: %d %s", w.Code, w.Body)
	}
	// Another person changed it since this page read it
	if w := call(http.MethodPut, "/teams/1", "alice", "Viewer", `{"rev":0,"email":["c@x.com"],"expect":{"email":[]}}`, a.teams.HandlePut); w.Code != http.StatusConflict {
		t.Errorf("a stale save: %d %s", w.Code, w.Body)
	}
	if w := test("bob", "Editor"); w.Code != http.StatusForbidden || len(rcpt()) != 0 {
		t.Errorf("a member sent a test email: %d, %v", w.Code, rcpt())
	}
	w = test("alice", "Viewer")
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	if w.Code != http.StatusOK || strings.Join(rcpt(), "|") != "a@x.com|b@x.com" {
		t.Fatalf("the test email: %d %s, recipients %v", w.Code, w.Body, rcpt())
	}
	if d, ok := rep.Deliveries[card.KindEmail]; !ok || !d.OK {
		t.Errorf("deliveries: %+v; want email working", rep.Deliveries)
	}
	// Removing the addresses forgets the result
	w = call(http.MethodPut, "/teams/1", "alice", "Viewer", `{"email":[]}`, a.teams.HandlePut)
	rep = teamsettings.Reply{}
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	if _, ok := rep.Deliveries[card.KindEmail]; w.Code != http.StatusOK || ok || len(rep.Settings.Email) != 0 {
		t.Errorf("clearing the addresses: %d %s", w.Code, w.Body)
	}
}

func TestTeamTestEmailNeedsSMTPSettings(t *testing.T) {
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	a := newInstanceWith(t, map[string]string{"stateEncryptionKey": testKey})
	defer a.Dispose()
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	put := httptest.NewRequest(http.MethodPut, "/teams/1", strings.NewReader(`{"email":["a@x.com"]}`))
	put.SetPathValue("id", "1")
	if w := httptest.NewRecorder(); func() int { a.teams.HandlePut(w, as(put, "alice", "Viewer")); return w.Code }() != http.StatusOK {
		t.Fatal("saving the address")
	}
	r := httptest.NewRequest(http.MethodPost, "/teams/1/test?kind=email", nil)
	r.SetPathValue("id", "1")
	w := httptest.NewRecorder()
	a.teams.HandleTest(w, as(r, "alice", "Viewer"))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "SMTP") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

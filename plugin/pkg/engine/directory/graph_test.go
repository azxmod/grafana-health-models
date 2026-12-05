package directory

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/directory/graphfake"
)

func client(f *graphfake.Fake) (*Client, func()) {
	srv := httptest.NewServer(f)
	return &Client{Base: srv.URL + "/graph/v1.0", HTTP: srv.Client(),
		Token: func(context.Context) (string, error) { return "t", nil },
		Sleep: func(context.Context, time.Duration) error { return nil }}, srv.Close
}

func setGroups(f *graphfake.Fake, n int) {
	var ms []graphfake.Member
	for i := range n {
		ms = append(ms, graphfake.Member{ID: string(rune('a' + i)), Mail: "u" + string(rune('a'+i)) + "@example.com"})
	}
	_ = f.Set(map[string][]graphfake.Member{"g1": ms})
}

func TestMembersPages(t *testing.T) {
	f := graphfake.New()
	setGroups(f, 5)
	f.SetMode(2, 0, 0)
	c, stop := client(f)
	defer stop()
	got, err := c.Members(context.Background(), "g1")
	if err != nil || len(got) != 5 {
		t.Fatalf("got %d members, %v", len(got), err)
	}
	if f.Requests != 3 {
		t.Errorf("%d requests, want 3 pages", f.Requests)
	}
}

func TestMembersRetriesThrottle(t *testing.T) {
	f := graphfake.New()
	setGroups(f, 2)
	f.SetMode(0, 2, 0)
	c, stop := client(f)
	defer stop()
	got, err := c.Members(context.Background(), "g1")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %d members, %v", len(got), err)
	}
	if f.Requests != 3 {
		t.Errorf("%d requests, want 2 throttled and 1 answered", f.Requests)
	}
}

func TestMembersGivesUpOnEndlessThrottle(t *testing.T) {
	f := graphfake.New()
	setGroups(f, 1)
	f.SetMode(0, 100, 0)
	c, stop := client(f)
	defer stop()
	if _, err := c.Members(context.Background(), "g1"); err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("err = %v", err)
	}
}

func TestMembersErrorsSayWhy(t *testing.T) {
	f := graphfake.New()
	setGroups(f, 1)
	c, stop := client(f)
	defer stop()
	if _, err := c.Members(context.Background(), "nope"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("unknown group: %v", err)
	}
	f.SetMode(0, 0, 403)
	_, err := c.Members(context.Background(), "g1")
	if err == nil || !strings.Contains(err.Error(), "GroupMember.Read.All") || !strings.Contains(err.Error(), "Authorization_RequestDenied") {
		t.Errorf("403: %v", err)
	}
}

func TestExists(t *testing.T) {
	f := graphfake.New()
	f.SetUsers([]graphfake.Member{{ID: "1", Mail: "Ann@Example.com", Login: "ann@corp"}, {ID: "2", Login: "o'neil@example.com"}}, 0)
	c, stop := client(f)
	defer stop()
	ctx := context.Background()
	for _, tc := range []struct {
		mail, login string
		want        bool
	}{
		{"ann@example.com", "", true},
		{"", "ANN@corp", true},
		{"nobody@example.com", "nobody", false},
		{"", "o'neil@example.com", true}, // a quote in the value is escaped
		{"", "", false},
	} {
		if got, err := c.Exists(ctx, tc.mail, tc.login); err != nil || got != tc.want {
			t.Errorf("%q %q: %v, %v", tc.mail, tc.login, got, err)
		}
	}
	f.SetUsers(nil, 403)
	if got, err := c.Exists(ctx, "ann@example.com", ""); err == nil || got || !strings.Contains(err.Error(), "User.Read.All") {
		t.Errorf("403: %v, %v", got, err)
	}
}

func TestRetryAfter(t *testing.T) {
	if retryAfter("3", 0) != 3*time.Second || retryAfter("", 2) != 4*time.Second || retryAfter("999", 0) != maxWait {
		t.Error("retryAfter")
	}
}

func TestConfigValidate(t *testing.T) {
	for c, ok := range map[Config]bool{
		{}: true, {Auth: AuthManagedIdentity}: true,
		{Auth: AuthFederated, TenantID: "t"}: false, {Auth: AuthFederated, TenantID: "t", ClientID: "c"}: true,
		{Auth: AuthSecret, TenantID: "t", ClientID: "c"}: false, {Auth: AuthSecret, TenantID: "t", ClientID: "c", Secret: "s"}: true,
		{Auth: AuthCertificate, TenantID: "t", ClientID: "c"}:                      false,
		{Auth: AuthCertificate, TenantID: "t", ClientID: "c", Certificate: "junk"}: false, // not a PEM
		{Auth: "other"}: false,
	} {
		if (c.Validate() == nil) != ok {
			t.Errorf("%+v: %v", c, c.Validate())
		}
	}
}

// A 200 page without a list of users is an error: it is never an empty group.
func TestAnswerWithoutValueIsAnError(t *testing.T) {
	for _, body := range []string{`{}`, `{"value":null}`, `<html>proxy</html>`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
		c := &Client{Base: srv.URL, HTTP: srv.Client(), Token: func(context.Context) (string, error) { return "t", nil }}
		if got, err := c.Members(context.Background(), "g"); err == nil {
			t.Errorf("%s: %v, no error", body, got)
		}
		if _, err := c.Exists(context.Background(), "a@example.com", ""); err == nil {
			t.Errorf("%s: Exists has no error", body)
		}
		srv.Close()
	}
	// An empty list is an empty group
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"value":[]}`)) }))
	defer srv.Close()
	c := &Client{Base: srv.URL, HTTP: srv.Client(), Token: func(context.Context) (string, error) { return "t", nil }}
	if got, err := c.Members(context.Background(), "g"); err != nil || len(got) != 0 {
		t.Errorf("empty list: %v, %v", got, err)
	}
}

// The managed identity reads its own tenant: the check says so when the setting names another.
func TestCheckSaysWhenTheIdentityIsInAnotherTenant(t *testing.T) {
	f := graphfake.New()
	c, stop := client(f)
	defer stop()
	jwt := func(tid string) string {
		return "h." + base64.RawURLEncoding.EncodeToString([]byte(`{"tid":"`+tid+`"}`)) + ".s"
	}
	c.Tenant = "TENANT-A"
	c.Token = func(context.Context) (string, error) { return jwt("tenant-b"), nil }
	if err := c.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "tenant-b") {
		t.Errorf("mismatch: %v", err)
	}
	c.Token = func(context.Context) (string, error) { return jwt("tenant-a"), nil }
	if err := c.Check(context.Background()); err != nil {
		t.Errorf("same tenant (case ignored): %v", err)
	}
	c.Token = func(context.Context) (string, error) { return "not-a-jwt", nil }
	if err := c.Check(context.Background()); err != nil {
		t.Errorf("a token that is no JWT: %v", err)
	}
}

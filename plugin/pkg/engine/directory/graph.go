package directory

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultBase is Microsoft Graph's address in the public cloud.
const DefaultBase = "https://graph.microsoft.com/v1.0"

const (
	// maxPages stops a group that never ends
	maxPages = 1000
	// maxRetries is how often a throttled or briefly failing request is sent again
	maxRetries = 5
	// maxWait caps the pause a Retry-After asks for
	maxWait = 60 * time.Second
)

// Member is a user in a group.
type Member struct {
	ID    string `json:"id"`
	Mail  string `json:"mail"`
	Login string `json:"userPrincipalName"`
}

// Client reads groups from Microsoft Graph.
type Client struct {
	// Base is the Graph address up to the version (DefaultBase when empty); the fake's in tests
	Base string
	HTTP *http.Client
	// Token gives the access token
	Token func(ctx context.Context) (string, error)
	// Tenant is the tenant the token must be for, when the sign-in doesn't ask for one (a managed identity reads its own
	// tenant): Check says when the token's is another
	Tenant string
	// Sleep waits between retries (nil: time.After)
	Sleep func(ctx context.Context, d time.Duration) error
}

// Members are the users of the group, direct and through nested groups (transitiveMembers), page by page. A group's
// users that have no mail still come, with their sign-in name.
func (c *Client) Members(ctx context.Context, group string) ([]Member, error) {
	next := c.base() + "/groups/" + url.PathEscape(group) + "/transitiveMembers/microsoft.graph.user?$select=id,mail,userPrincipalName&$top=999"
	var all []Member
	for page := 0; next != ""; page++ {
		if page >= maxPages {
			return nil, fmt.Errorf("group %s has more than %d pages of members", group, maxPages)
		}
		var r struct {
			Value json.RawMessage `json:"value"`
			Next  string          `json:"@odata.nextLink"`
		}
		if err := c.get(ctx, next, &r); err != nil {
			return nil, err
		}
		page, err := members(r.Value)
		if err != nil {
			return nil, fmt.Errorf("group %s: %w", group, err)
		}
		all = append(all, page...)
		next = r.Next
	}
	return all, nil
}

// members reads the value of a page: a list, possibly empty. An answer without one (`{}`, `null`, another service's JSON)
// is an error, never an empty group.
func members(raw json.RawMessage) ([]Member, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, errors.New("Microsoft Graph answered without a list of users (a proxy or another service in the way?)")
	}
	var out []Member
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("Microsoft Graph's list of users can't be read: %w", err)
	}
	return out, nil
}

// Exists says whether the tenant has a user with that mail or that sign-in name (User.Read.All): a team admin who isn't
// in the group is kept while the directory still has them. Either value may be empty. A refusal is an error, which
// never means "not found".
func (c *Client) Exists(ctx context.Context, mail, login string) (bool, error) {
	var terms []string
	if mail = strings.TrimSpace(mail); mail != "" {
		terms = append(terms, "mail eq '"+odataQuote(mail)+"'")
	}
	if login = strings.TrimSpace(login); login != "" {
		terms = append(terms, "userPrincipalName eq '"+odataQuote(login)+"'")
	}
	if len(terms) == 0 {
		return false, nil
	}
	q := url.Values{"$filter": {strings.Join(terms, " or ")}, "$select": {"id,mail,userPrincipalName"}, "$top": {"2"}}
	var r struct {
		Value json.RawMessage `json:"value"`
	}
	if err := c.get(ctx, c.base()+"/users?"+strings.ReplaceAll(q.Encode(), "+", "%20"), &r); err != nil {
		return false, err
	}
	found, err := members(r.Value)
	if err != nil {
		return false, err
	}
	for _, u := range found {
		if (mail != "" && strings.EqualFold(u.Mail, mail)) || (login != "" && strings.EqualFold(u.Login, login)) {
			return true, nil
		}
	}
	return false, nil
}

// odataQuote doubles the single quotes of a value inside an OData string.
func odataQuote(s string) string { return strings.ReplaceAll(s, "'", "''") }

// Check signs in and reads one group (the Configuration page's check): nil when Graph answers.
func (c *Client) Check(ctx context.Context) error {
	if c.Tenant != "" {
		tok, err := c.Token(ctx)
		if err != nil {
			return fmt.Errorf("can't get a Microsoft Graph token: %w", err)
		}
		if tid := tokenTenant(tok); tid != "" && !strings.EqualFold(tid, c.Tenant) {
			return fmt.Errorf("the managed identity is in tenant %s, not the configured %s: it reads the groups of its own tenant, so set the Tenant ID to that one or sign in another way", tid, c.Tenant)
		}
	}
	var r struct{}
	return c.get(ctx, c.base()+"/groups?$top=1&$select=id", &r)
}

// tokenTenant is the `tid` claim of a JWT access token, "" when the token has none or is no JWT. The signature is not
// checked: the claim only explains a setting.
func tokenTenant(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var c struct {
		TID string `json:"tid"`
	}
	_ = json.Unmarshal(raw, &c)
	return c.TID
}

func (c *Client) base() string {
	if c.Base != "" {
		return strings.TrimRight(c.Base, "/")
	}
	return DefaultBase
}

// get reads one URL as JSON, sending it again after a 429 (and 503/504) for the time Retry-After asks.
func (c *Client) get(ctx context.Context, u string, out any) error {
	for try := 0; ; try++ {
		tok, err := c.Token(ctx)
		if err != nil {
			return fmt.Errorf("can't get a Microsoft Graph token: %w", err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Accept", "application/json")
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return fmt.Errorf("Microsoft Graph can't be reached: %w", err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		resp.Body.Close()
		switch {
		case resp.StatusCode < 300:
			return json.Unmarshal(b, out)
		case (resp.StatusCode == 429 || resp.StatusCode == 503 || resp.StatusCode == 504) && try < maxRetries:
			wait := retryAfter(resp.Header.Get("Retry-After"), try)
			if err := c.sleep(ctx, wait); err != nil {
				return err
			}
		default:
			return graphError(resp.StatusCode, b)
		}
	}
}

func (c *Client) sleep(ctx context.Context, d time.Duration) error {
	if c.Sleep != nil {
		return c.Sleep(ctx, d)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// retryAfter is the pause the header asks for (seconds), else a growing one, never more than maxWait.
func retryAfter(h string, try int) time.Duration {
	d := time.Duration(1<<try) * time.Second
	if s, err := strconv.Atoi(strings.TrimSpace(h)); err == nil && s >= 0 {
		d = time.Duration(s) * time.Second
	}
	return min(d, maxWait)
}

// graphError is Graph's refusal in words: its code and message, and for a 403 what is missing.
func graphError(status int, body []byte) error {
	var e struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	_ = json.Unmarshal(body, &e)
	msg := fmt.Sprintf("Microsoft Graph answered %d", status)
	if e.Error.Code != "" {
		msg += " " + e.Error.Code
	}
	if e.Error.Message != "" {
		msg += ": " + e.Error.Message
	}
	switch status {
	case http.StatusForbidden:
		msg += " (the app needs application permissions with admin consent: GroupMember.Read.All to read groups, User.Read.All to look up users)"
	case http.StatusNotFound:
		msg += " (no such group in the tenant)"
	}
	return fmt.Errorf("%s", msg)
}

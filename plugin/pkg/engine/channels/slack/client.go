package slack

import (
	"bytes"
	"context"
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

// Client is the part of Slack's Web API the channel uses, signed in with a bot token (xoxb-…). Every call is made by
// the bot, from Grafana outward: no inbound request is needed.
type Client struct {
	token string
	// base is the API's address with a trailing slash (https://slack.com/api/)
	base string
	http *http.Client
}

// DefaultBase is Slack's Web API.
const DefaultBase = "https://slack.com/api/"

// NewClient is a client for the API at base ("": Slack's) with a bot token.
func NewClient(token, base string, client *http.Client) *Client {
	if base == "" {
		base = DefaultBase
	}
	return &Client{token: token, base: strings.TrimRight(base, "/") + "/", http: client}
}

// apiError is a failed call: Slack's error code ("channel_not_found") or the HTTP status.
type apiError struct {
	method string
	code   string
	status int
	needed string
}

func (e *apiError) Error() string {
	if e.code != "" {
		return fmt.Sprintf("slack %s: %s", e.method, e.code)
	}
	return fmt.Sprintf("slack %s: HTTP %d", e.method, e.status)
}

// A throttled call (429) is sent again once, after Retry-After, when that is at most maxWait; a longer wait fails the call
// at once, so a throttled channel can't hold up the cards of other teams: the notifier's own retry takes it from there.
const (
	maxAttempts = 2
	maxWait     = 5 * time.Second
)

// call makes a Web API call with a JSON body (or the query for a GET) and reads the answer into out.
func (c *Client) call(ctx context.Context, method string, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	for attempt := 1; ; attempt++ {
		wait, err := c.try(ctx, method, payload, nil, out)
		if wait == 0 || attempt == maxAttempts || wait > maxWait {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// try makes one request; wait > 0 means Slack throttled it and it may be sent again after that long.
func (c *Client) try(ctx context.Context, method string, payload []byte, query url.Values, out any) (time.Duration, error) {
	verb := http.MethodPost
	target := c.base + method
	var rd io.Reader
	if payload == nil {
		verb = http.MethodGet
		if len(query) > 0 {
			target += "?" + query.Encode()
		}
	} else {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, verb, target, rd)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("slack %s: %w", method, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusTooManyRequests {
		return retryAfter(resp.Header.Get("Retry-After")), &apiError{method: method, code: "ratelimited", status: resp.StatusCode}
	}
	if resp.StatusCode >= 300 {
		return 0, &apiError{method: method, status: resp.StatusCode}
	}
	var head struct {
		OK     bool   `json:"ok"`
		Error  string `json:"error"`
		Needed string `json:"needed"`
	}
	if err := json.Unmarshal(b, &head); err != nil {
		return 0, fmt.Errorf("slack %s: unreadable answer: %w", method, err)
	}
	if !head.OK {
		return 0, &apiError{method: method, code: head.Error, status: resp.StatusCode, needed: head.Needed}
	}
	if out != nil {
		return 0, json.Unmarshal(b, out)
	}
	return 0, nil
}

// get makes a GET call with a query.
func (c *Client) get(ctx context.Context, method string, query url.Values, out any) error {
	for attempt := 1; ; attempt++ {
		wait, err := c.try(ctx, method, nil, query, out)
		if wait == 0 || attempt == maxAttempts || wait > maxWait {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// retryAfter reads a Retry-After header in seconds (1 s when missing or unreadable).
func retryAfter(h string) time.Duration {
	s, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || s < 1 {
		s = 1
	}
	return time.Duration(s) * time.Second
}

// Message is what a post or an update sends: the channel, the fallback text and the blocks; TS is the message to update,
// ThreadTS the thread to reply in.
type message struct {
	Channel     string           `json:"channel"`
	Text        string           `json:"text"`
	Blocks      []map[string]any `json:"blocks,omitempty"`
	TS          string           `json:"ts,omitempty"`
	ThreadTS    string           `json:"thread_ts,omitempty"`
	UnfurlLinks bool             `json:"unfurl_links"`
	UnfurlMedia bool             `json:"unfurl_media"`
}

// post is chat.postMessage; it returns the message's channel and ts.
func (c *Client) post(ctx context.Context, m message) (channel, ts string, err error) {
	var out struct {
		Channel string `json:"channel"`
		TS      string `json:"ts"`
	}
	if err := c.call(ctx, "chat.postMessage", m, &out); err != nil {
		return "", "", err
	}
	if out.TS == "" {
		return "", "", errors.New("slack chat.postMessage: no message timestamp in the answer")
	}
	return out.Channel, out.TS, nil
}

// update is chat.update.
func (c *Client) update(ctx context.Context, m message) error {
	return c.call(ctx, "chat.update", m, nil)
}

// permalink is chat.getPermalink: the address of the message in Slack.
func (c *Client) permalink(ctx context.Context, channel, ts string) (string, error) {
	var out struct {
		Permalink string `json:"permalink"`
	}
	err := c.get(ctx, "chat.getPermalink", url.Values{"channel": {channel}, "message_ts": {ts}}, &out)
	return out.Permalink, err
}

// upload puts a PNG in Slack with the files upload v2 calls (files.getUploadURLExternal, the upload, then
// files.completeUploadExternal without a channel: the file is the app's, shown by an image block) and returns its ID.
func (c *Client) upload(ctx context.Context, name string, png []byte) (string, error) {
	var start struct {
		UploadURL string `json:"upload_url"`
		FileID    string `json:"file_id"`
	}
	if err := c.get(ctx, "files.getUploadURLExternal", url.Values{"filename": {name}, "length": {strconv.Itoa(len(png))}}, &start); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, start.UploadURL, bytes.NewReader(png))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("slack upload: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", &apiError{method: "upload", status: resp.StatusCode}
	}
	done := map[string]any{"files": []map[string]string{{"id": start.FileID, "title": name}}}
	if err := c.call(ctx, "files.completeUploadExternal", done, nil); err != nil {
		return "", err
	}
	return start.FileID, nil
}

// userGroup is a Slack user group.
type userGroup struct {
	ID     string `json:"id"`
	Handle string `json:"handle"`
	Name   string `json:"name"`
}

// userGroups is usergroups.list: the workspace's user groups that are enabled.
func (c *Client) userGroups(ctx context.Context) ([]userGroup, error) {
	var out struct {
		Groups []userGroup `json:"usergroups"`
	}
	err := c.get(ctx, "usergroups.list", url.Values{"include_disabled": {"false"}}, &out)
	return out.Groups, err
}

// channelInfo is conversations.info: whether the channel exists and the bot is in it.
func (c *Client) channelInfo(ctx context.Context, channel string) (isMember bool, err error) {
	var out struct {
		Channel struct {
			IsMember bool `json:"is_member"`
		} `json:"channel"`
	}
	err = c.get(ctx, "conversations.info", url.Values{"channel": {channel}}, &out)
	return out.Channel.IsMember, err
}

// authTest is auth.test: the sign-in check of the Configuration page, and the bot's name.
func (c *Client) authTest(ctx context.Context) (bot string, err error) {
	var out struct {
		User string `json:"user"`
	}
	err = c.get(ctx, "auth.test", nil, &out)
	return out.User, err
}

// deleteFile is files.delete: a file the app uploaded and no card shows any more.
func (c *Client) deleteFile(ctx context.Context, id string) error {
	return c.call(ctx, "files.delete", map[string]string{"file": id}, nil)
}

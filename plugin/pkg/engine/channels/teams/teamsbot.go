package teams

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/connector"
)

// Bot posts cards into a Teams channel as a bot and updates them later, through the Bot Connector REST API
// (https://learn.microsoft.com/azure/bot-service/rest-api/bot-framework-rest-connector-api-reference). Unlike a
// Workflow link, which only posts, it gets each message's ID back, so a resolved alert updates its card in place.
// Send-only: the bot needs no messaging endpoint, so Grafana stays unreachable from outside.
type Bot struct {
	appID, tenantID, channelID string
	// teamsTenantID is the tenant of the Teams channels, sent with each post; tenantID (the bot's, where it signs in) when empty
	teamsTenantID string
	serviceURL    string // ends with "/"
	// graphURL is Microsoft Graph's address (ends with "/"), where the tags are read (ListTags)
	graphURL string
	cred     azcore.TokenCredential
	http     *http.Client
}

// FakeServiceEnv is the ini key (GF_PLUGIN_<KEY>) that switches the app to the fake Bot Connector, for local testing
// (NewFakeBot, channels.go); a real service URL never goes with it.
const FakeServiceEnv = "GF_PLUGIN_TEAMS_FAKE_SERVICE_URL"

// botScope is the Bot Connector's token scope (single-tenant bots get it from their own tenant).
const botScope = "https://api.botframework.com/.default"

// defaultServiceURL is the public cloud's service URL for proactive messages, when no incoming activity gave one.
const defaultServiceURL = "https://smba.trafficmanager.net/teams/"

// NewBot is a bot that signs in as its app registration (appID, secret) in tenantID; channelID is its default
// channel, serviceURL the Bot Connector's ("": the public cloud's).
func NewBot(appID, secret, tenantID, channelID, serviceURL string, client *http.Client) (*Bot, error) {
	cred, err := azidentity.NewClientSecretCredential(tenantID, appID, secret, nil)
	if err != nil {
		return nil, err
	}
	return newBotWithCredential(appID, tenantID, channelID, serviceURL, cred, client), nil
}

// newBotWithCredential is a bot that gets its tokens from cred (NewBot: the app registration's secret).
func newBotWithCredential(appID, tenantID, channelID, serviceURL string, cred azcore.TokenCredential, client *http.Client) *Bot {
	if serviceURL == "" {
		serviceURL = defaultServiceURL
	}
	return &Bot{appID: appID, tenantID: tenantID, channelID: channelID,
		serviceURL: strings.TrimRight(serviceURL, "/") + "/", graphURL: defaultGraphURL, cred: cred, http: client}
}

// InTeamsTenant says the Teams channels are in another tenant than the bot's (the bot is registered in one tenant and
// its Teams app is used in another). The sign-in keeps the bot's tenant; "" keeps it for the channels too.
func (b *Bot) InTeamsTenant(id string) *Bot {
	b.teamsTenantID = id
	return b
}

func (b *Bot) channelTenant() string {
	if b.teamsTenantID != "" {
		return b.teamsTenantID
	}
	return b.tenantID
}

// NewFakeBot is a bot for the fake Bot Connector (teamsfake, run by pkg/cmd/fakechat) at serviceURL: it signs in
// to nothing (the fake takes any token) and posts to channelID. Only for local testing (channels.go's
// GF_PLUGIN_TEAMS_FAKE_SERVICE_URL); a real service URL never goes with it.
func NewFakeBot(serviceURL, channelID string, client *http.Client) *Bot {
	b := newBotWithCredential("fake-bot", "fake-tenant", channelID, serviceURL, localFakeCred{}, client)
	b.graphURL = b.serviceURL + "graph/" // the fake answers the tag list there
	return b
}

// localFakeCred is the token of NewFakeBot.
type localFakeCred struct{}

func (localFakeCred) GetToken(context.Context, policy.TokenRequestOptions) (azcore.AccessToken, error) {
	return azcore.AccessToken{Token: "fake", ExpiresOn: time.Now().Add(time.Hour)}, nil
}

// SignIn asks Entra for the bot's token and posts nothing: the Configuration page's check that the app ID, tenant and
// secret still work (an expired secret fails here before a card does).
func (b *Bot) SignIn(ctx context.Context) error {
	_, err := b.cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{botScope}})
	return err
}

// teamsRef identifies a posted card: the channel conversation (the new thread) and its first activity. Stored as a
// card.Ref's ID (teams.go).
type teamsRef struct {
	ConversationID string `json:"conversationId"`
	ActivityID     string `json:"activityId"`
}

// post starts a new thread in the channel (a channel ID; "" for the bot's default channel) with the activity (a
// message with the card).
func (b *Bot) post(ctx context.Context, channel string, activity map[string]any) (teamsRef, error) {
	if channel == "" {
		channel = b.channelID
	}
	raw, err := json.Marshal(activity)
	if err != nil {
		return teamsRef{}, err
	}
	body := connector.ConversationParameters{
		IsGroup:  true,
		Activity: raw,
		Bot:      connector.Account{ID: b.appID},
		ChannelData: connector.ChannelData{
			Channel: connector.Account{ID: channel},
			Tenant:  connector.Account{ID: b.channelTenant()},
		},
		TenantID: b.channelTenant(),
	}
	var ref connector.ResourceResponse
	if err := b.call(ctx, http.MethodPost, connector.Conversations, body, &ref); err != nil {
		return teamsRef{}, err
	}
	if ref.ID == "" || ref.ActivityID == "" {
		return teamsRef{}, fmt.Errorf("teams bot: the post returned no message ID")
	}
	return teamsRef{ConversationID: ref.ID, ActivityID: ref.ActivityID}, nil
}

// update replaces a posted message with a new activity.
func (b *Bot) update(ctx context.Context, ref teamsRef, activity map[string]any) error {
	return b.call(ctx, http.MethodPut, connector.ActivityPath(ref.ConversationID, ref.ActivityID), activity, nil)
}

// reply posts the activity in the posted card's thread (Bot Connector "Reply to activity"; the card's conversation
// is its thread).
func (b *Bot) reply(ctx context.Context, ref teamsRef, activity map[string]any) error {
	var r connector.ResourceResponse
	return b.call(ctx, http.MethodPost, connector.ActivityPath(ref.ConversationID, ref.ActivityID), activity, &r)
}

// check asks Teams for the channel's members and posts nothing: it answers like a post would when the app isn't in
// the team or the channel is gone. A 5xx on the paged call is asked again as the plain one (a shared channel).
func (b *Bot) check(ctx context.Context, channel string) error {
	if channel == "" {
		channel = b.channelID
	}
	_, err := b.try(ctx, http.MethodGet, connector.PagedMembersPath(channel), nil, nil)
	var be *botError
	if errors.As(err, &be) && be.status >= http.StatusInternalServerError {
		_, err = b.try(ctx, http.MethodGet, connector.MembersPath(channel), nil, nil)
	}
	return err
}

// maxAttempts and maxWait bound the retries on 429 (throttled) and 503 (busy), which wait as long as Retry-After
// says (Microsoft's guidance for its REST APIs); Grafana retries the whole notification after that.
const (
	maxAttempts = 3
	maxWait     = 30 * time.Second
)

func (b *Bot) call(ctx context.Context, method, path string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	for attempt := 1; ; attempt++ {
		wait, err := b.try(ctx, method, path, payload, out)
		if wait == 0 || attempt == maxAttempts {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// try makes one request; wait > 0 means it may be retried after that long.
func (b *Bot) try(ctx context.Context, method, path string, payload []byte, out any) (wait time.Duration, err error) {
	tok, err := b.cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{botScope}})
	if err != nil {
		return 0, signInError{fmt.Errorf("teams bot: token: %w", err)}
	}
	req, err := http.NewRequestWithContext(ctx, method, b.serviceURL+path, bytes.NewReader(payload))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+tok.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("teams bot: %w", err)
	}
	defer resp.Body.Close()
	b2, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode >= 300 {
		err := &botError{status: resp.StatusCode, answer: string(b2), msg: fmt.Sprintf("teams bot: %s %s: %s %.300s", method, path, resp.Status, b2)}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
			return retryAfter(resp.Header.Get("Retry-After")), err
		}
		return 0, err
	}
	if out != nil {
		return 0, json.Unmarshal(b2, out)
	}
	return 0, nil
}

// retryAfter reads a Retry-After header in seconds (1 s when missing or unreadable), capped at maxWait.
func retryAfter(h string) time.Duration {
	s, err := strconv.Atoi(strings.TrimSpace(h))
	if err != nil || s < 1 {
		s = 1
	}
	return min(time.Duration(s)*time.Second, maxWait)
}

type botError struct {
	status int
	msg    string
	// answer is what Teams answered, without the request's path (which says "conversations" on every call)
	answer string
}

func (e *botError) Error() string { return e.msg }

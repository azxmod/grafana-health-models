package teams

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// Tags of a Teams team, which a card can mention (docs/notifications). The list is read live from Microsoft Graph
// (List teamworkTags, https://learn.microsoft.com/graph/api/teamworktag-list) with the bot's own token: the Teams
// app asks for the resource-specific consent TeamworkTag.Read.Group in its manifest (teams-app/), which the team
// grants when the app is added to it. No permission is set on the bot's app registration.

// graphScope is Microsoft Graph's token scope; defaultGraphURL its public cloud address.
const (
	graphScope      = "https://graph.microsoft.com/.default"
	defaultGraphURL = "https://graph.microsoft.com/v1.0/"
)

// ErrTagsDenied is a tag list the app may not read: the team never granted the Teams app TeamworkTag.Read.Group (the
// app was added before the manifest asked for it, or the team's owners declined).
var ErrTagsDenied = errors.New("the Teams app may not read this team's tags: update the app in the team in Teams (its manifest asks for TeamworkTag.Read.Group)")

// graphTag is one tag of Graph's list.
type graphTag struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

// ListTags are the tags of the Teams team (its Microsoft 365 group's ID, the groupId of a channel's link) as the team
// defines them; the ID of each is what a mention names (Graph's, base64 as Graph writes it).
func (b *Bot) ListTags(ctx context.Context, team string) ([]card.Tag, error) {
	if team == "" {
		return nil, errors.New("the team's Teams team is not known: paste the channel's link, not only its ID")
	}
	var out []card.Tag
	next := b.graphURL + "teams/" + url.PathEscape(team) + "/tags"
	for pages := 0; next != "" && pages < 10; pages++ {
		var page struct {
			Value []graphTag `json:"value"`
			Next  string     `json:"@odata.nextLink"`
		}
		if err := b.graph(ctx, next, &page); err != nil {
			return nil, err
		}
		for _, t := range page.Value {
			if t.ID != "" && t.DisplayName != "" {
				out = append(out, card.Tag{ID: t.ID, Name: t.DisplayName})
			}
		}
		next = page.Next
	}
	return out, nil
}

// graph is one GET of Microsoft Graph with the bot's token.
func (b *Bot) graph(ctx context.Context, target string, out any) error {
	tok, err := b.cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{graphScope}})
	if err != nil {
		return signInError{fmt.Errorf("teams bot: graph token: %w", err)}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok.Token)
	resp, err := b.http.Do(req)
	if err != nil {
		return fmt.Errorf("teams bot: graph: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%w (%s)", ErrTagsDenied, resp.Status)
	case resp.StatusCode >= 300:
		return fmt.Errorf("teams bot: graph: %s %.300s", resp.Status, body)
	}
	return json.Unmarshal(body, out)
}

// tagRefused is whether the chat refused a message because of a tag it mentions (a deleted tag, a channel that
// takes none: Teams answers 400 naming the tag).
func tagRefused(err error) bool {
	var be *botError
	return errors.As(err, &be) && be.status == http.StatusBadRequest && strings.Contains(strings.ToLower(be.answer), "tag")
}

// droppedReason is what a delivery says when a card went without its mentions.
const droppedReason = "Mentions left out: Teams refused a tag (deleted, or this channel doesn't take tag mentions). Check the team's mentions."

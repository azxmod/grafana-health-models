package teams

import (
	"context"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/teamsfake"
)

// The link of a post is the thread's root in its channel, in the tenant and, when the team's group is known, its group;
// ParseLink reads it back to the same card.
func TestPostLinkIsTheThreadsMessageLink(t *testing.T) {
	f := teamsfake.New()
	ch := testBot(t, f)
	ch.Bot.InTeamsTenant("tenant-b")
	n := notice("Degraded")
	n.Space = "00000000-0000-0000-0000-000000000003"
	ref, err := ch.Post(context.Background(), "", n)
	if err != nil {
		t.Fatal(err)
	}
	want := "https://teams.microsoft.com/l/message/19:chan@thread.tacv2/1?groupId=00000000-0000-0000-0000-000000000003&parentMessageId=1&tenantId=tenant-b"
	if ref.Link != want {
		t.Fatalf("link %q, want %q", ref.Link, want)
	}
	back, err := ch.ParseLink(ref.Link)
	if err != nil || !back.Same(ref) {
		t.Errorf("parse: %+v, %v", back, err)
	}
	// No group known: the link goes without it; a channel of the post is named, not the default
	ref, err = ch.Post(context.Background(), "19:other@thread.tacv2", notice("Degraded"))
	if err != nil || ref.Link != "https://teams.microsoft.com/l/message/19:other@thread.tacv2/2?parentMessageId=2&tenantId=tenant-b" {
		t.Errorf("without a group: %q, %v", ref.Link, err)
	}
}

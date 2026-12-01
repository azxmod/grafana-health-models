package notify

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// tokenOn is the Resolve token on the card as last drawn.
func tokenOn(t *testing.T, f *fakeBot) string {
	t.Helper()
	s := notifytest.LastUpdate(t, f)
	_, rest, ok := strings.Cut(s, "resolve?c=")
	if !ok {
		t.Fatalf("no Resolve link on the card:\n%s", s)
	}
	end := strings.IndexAny(rest, `"&`)
	return rest[:end]
}

func TestTheWatcherRenewsTheResolveLinkOfAnOpenCardBeforeItExpires(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.signer = card.NewSigner("s")
	firing := notifytest.On("checkout", "firing", "Unhealthy")
	sendAll(t, n, firing)
	key := records.CardKeyOf(card.KindTeams, card.GroupKey(firing))
	rec, _ := n.messages.Get(key)
	ctx := context.Background()

	// Fresh: nothing to renew
	updates := len(f.Updates)
	n.renewLinks(ctx)
	if len(f.Updates) != updates {
		t.Fatalf("a fresh card was drawn again")
	}

	// 28 days after its last notification the link has 2 days left: it is renewed
	rec.At = time.Now().Add(-28 * 24 * time.Hour)
	if err := n.messages.Put(key, rec); err != nil {
		t.Fatal(err)
	}
	n.renewLinks(ctx)
	if len(f.Updates) != updates+1 {
		t.Fatalf("updates = %d, want the card drawn again", len(f.Updates)-updates)
	}
	claims, err := n.signer.Verify(tokenOn(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if left := time.Until(time.Unix(claims.Expires, 0)); left < 29*24*time.Hour {
		t.Errorf("the new link has %v left, want about 30 days", left)
	}
	if got, _ := n.messages.Get(key); got.Stale || got.Signed.IsZero() {
		t.Errorf("the record = %+v, want it renewed and not stale", got)
	}
}

package notify

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// checkedBot is a bot whose check answers err.
type checkedBot struct {
	*fakeBot
	err    error
	checks int
}

func (c *checkedBot) Check(context.Context, string) error {
	c.checks++
	return c.err
}

func checkNotifier(t *testing.T) (*Notifier, *checkedBot) {
	bot := &checkedBot{fakeBot: &fakeBot{}}
	n, _ := testNotifier(t, bot.fakeBot)
	n.channels[card.KindTeams] = bot
	n.ops = teamsOps(Team{ID: "7", Targets: map[string]string{card.KindTeams: "19:channel"}})
	return n, bot
}

func checkNow(n *Notifier) {
	n.channelsChecked = time.Time{}
	n.checkChannels(context.Background())
}

// The check gives a channel its result before any card, reports what it knows, and ends only what it can see.
func TestChannelCheck(t *testing.T) {
	n, bot := checkNotifier(t)
	checkNow(n)
	if d := n.messages.Deliveries("7")[card.KindTeams]; !d.OK {
		t.Fatalf("a passing check of a new channel: %+v; want working", d)
	}
	// The app was removed: failing, with the next step
	bot.err = &card.Failure{Reason: "The app isn't in this team", Next: "Add the app", Checkable: true, Err: errors.New("403")}
	checkNow(n)
	if d := n.messages.Deliveries("7")[card.KindTeams]; d.OK || d.Error != "The app isn't in this team" || d.Next != "Add the app" || !d.Checkable {
		t.Fatalf("a failing check: %+v", d)
	}
	// Teams doesn't answer the check: nothing changes
	bot.err = errors.New("502 ServiceError")
	checkNow(n)
	if d := n.messages.Deliveries("7")[card.KindTeams]; d.OK || d.Error != "The app isn't in this team" {
		t.Errorf("a check that failed itself changed the result: %+v", d)
	}
	// Added again: working
	bot.err = nil
	checkNow(n)
	if d := n.messages.Deliveries("7")[card.KindTeams]; !d.OK {
		t.Errorf("a passing check after a failure it sees: %+v; want working", d)
	}
	// A post that failed for a reason the check can't see stays failing
	n.noteDelivery(dest{team: "7", kind: card.KindTeams}, errors.New("teams bot: 500 boom"))
	checkNow(n)
	if d := n.messages.Deliveries("7")[card.KindTeams]; d.OK {
		t.Errorf("a passing check ended a failure it can't see: %+v", d)
	}
}

// The channels are asked at most every channelCheckEvery.
func TestChannelCheckIsRare(t *testing.T) {
	n, bot := checkNotifier(t)
	n.checkChannels(context.Background())
	n.checkChannels(context.Background())
	if bot.checks != 1 {
		t.Errorf("%d checks; want one", bot.checks)
	}
}

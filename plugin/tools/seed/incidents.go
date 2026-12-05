package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// waitFor is how long a step waits for a card to open or close: a signal's refresh, the alert rule's pending time and
// the notifier's round.
const (
	waitFor  = 8 * time.Minute
	pollEach = 5 * time.Second
)

// openCard is a row of the cards resource.
type openCard struct {
	Card    string `json:"card"`
	ModelID string `json:"modelId"`
	Entity  string `json:"entity"`
	// Test marks a card of tools/card, which is never the scenario's
	Test  bool      `json:"test"`
	Since time.Time `json:"since"`
}

// cardOf is the open card of the online-shop commitment (its ID or its title), if there is one.
func cardOf(cards []openCard, entity, title string) (openCard, bool) {
	for _, c := range cards {
		if !c.Test && c.ModelID == shop && (strings.EqualFold(c.Entity, entity) || strings.EqualFold(c.Entity, title)) {
			return c, true
		}
	}
	return openCard{}, false
}

// noOpenCards stops the run while a real card is open for an entity the plan raises: its wait-card would be satisfied by
// that card, not by the scenario's.
func noOpenCards(ctx context.Context, c *client, plan []step) error {
	cards, err := c.openCards(ctx)
	if err != nil {
		return err
	}
	for _, s := range plan {
		if s.Kind != kWaitCard {
			continue
		}
		if card, ok := cardOf(cards, s.Entity, s.Title); ok {
			return fmt.Errorf("a card of %s is already open (since %s): resolve it or let it close, then run again", s.Title, card.Since.Format(time.RFC3339))
		}
	}
	return nil
}

// playIncidents runs the plan; the demo is reset when it ends, fails or is interrupted.
func playIncidents(ctx context.Context, c *client, out *printer, plan []step) (err error) {
	defer func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		if rerr := c.demoPost(rctx, "/reset"); rerr != nil {
			err = errors.Join(err, fmt.Errorf("resetting the demo: %w", rerr))
		} else {
			out.say(kReset, "every service healthy")
		}
	}()
	if err := noOpenCards(ctx, c, plan); err != nil {
		return err
	}
	var episodes int
	var windowsEnd time.Time // when the last window made by a step ends
	last := ""
	for _, s := range plan {
		if err := ctx.Err(); err != nil {
			return errors.New("interrupted")
		}
		if s.Name != last && s.Kind != kPause && s.Kind != kReset {
			last = s.Name
			out.say("scenario", s.Name, "scenario", s.Name)
		}
		switch s.Kind {
		case kSet:
			out.say(s.Kind, s.describe(), "service", s.Service, "state", s.State)
			if err := c.demoPost(ctx, "/services/"+s.Service+"?state="+s.State); err != nil {
				return err
			}
		case kWaitCard:
			if _, err := c.waitCard(ctx, s, true); err != nil {
				return err
			}
			episodes++
			out.say(s.Kind, "the card of "+s.Title+" is open", "entity", s.Entity)
		case kWaitClosed:
			if _, err := c.waitCard(ctx, s, false); err != nil {
				return err
			}
			out.say(s.Kind, "the card of "+s.Title+" is closed", "entity", s.Entity)
		case kMute, kResolve:
			if err := c.handle(ctx, s); err != nil {
				return err
			}
			out.say(s.Kind, s.describe(), "entity", s.Entity, "reason", s.Reason)
		case kWindow:
			made, err := makeWindow(ctx, c, out, s.Window, false, time.Now())
			if err != nil {
				return err
			}
			if made {
				windowsEnd = time.Now().Add(s.Window.Duration)
			}
		case kPause:
			out.say(s.Kind, s.Pause.Round(time.Second).String())
			select {
			case <-time.After(s.Pause):
			case <-ctx.Done():
			}
		}
	}
	// The windows made here end by themselves: the run waits for them, so they are on the Past tab when it is over
	if wait := time.Until(windowsEnd.Add(5 * time.Second)); wait > 0 {
		out.say("wait", "until the last window has ended: "+wait.Round(time.Second).String())
		select {
		case <-time.After(wait):
		case <-ctx.Done():
		}
	}
	out.say("done", fmt.Sprintf("%d alerts raised", episodes), "alerts", episodes)
	return nil
}

// openCards reads the Open cards resource.
func (c *client) openCards(ctx context.Context) ([]openCard, error) {
	var cards []openCard
	err := c.resource(ctx, "GET", "cards", nil, nil, &cards)
	return cards, err
}

// waitCard polls until the entity's card is open (open true) or gone.
func (c *client) waitCard(ctx context.Context, s step, open bool) (openCard, error) {
	started := time.Now()
	deadline := started.Add(waitFor)
	for {
		cards, err := c.openCards(ctx)
		if err != nil {
			return openCard{}, err
		}
		card, found := cardOf(cards, s.Entity, s.Title)
		// An open card counts when it fired after this step began: an older one is not this step's
		if found && open && card.Since.Before(started) {
			found = false
		}
		if found == open {
			return card, nil
		}
		if time.Now().After(deadline) {
			return openCard{}, fmt.Errorf("%s: no change of its card within %s (is its model's Notifications on, with an owner?)", s.Title, waitFor)
		}
		select {
		case <-time.After(pollEach):
		case <-ctx.Done():
			return openCard{}, errors.New("interrupted")
		}
	}
}

// handle mutes or resolves the entity's open alert, through the resources the Alerts page's drawer posts to.
func (c *client) handle(ctx context.Context, s step) error {
	card, ok, err := c.findCard(ctx, s)
	if err != nil || !ok {
		return fmt.Errorf("%s: no open card to %s %v", s.Title, s.Kind, err)
	}
	if s.Kind == kMute {
		return c.resource(ctx, "POST", "mute", nil, url.Values{"scope": {"alert"}, "card": {card.Card}, "action": {"mute"}, "for": {s.For}, "reason": {s.Reason}}, nil)
	}
	return c.resource(ctx, "POST", "handle", nil, url.Values{"card": {card.Card}, "action": {"resolve"}, "reason": {s.Reason}}, nil)
}

func (c *client) findCard(ctx context.Context, s step) (openCard, bool, error) {
	cards, err := c.openCards(ctx)
	if err != nil {
		return openCard{}, false, err
	}
	card, ok := cardOf(cards, s.Entity, s.Title)
	return card, ok, nil
}

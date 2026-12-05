package card

import (
	"strconv"
	"time"
)

// An alert that fires again soon after its card recovered is the same incident, not a new one: the card goes back to
// firing in place (the notifier's flap rule). The thread says it twice only: FlapLine at the first fire again, FlapEndLine
// when the entity stays healthy for the whole cooldown. The card itself shows Flapped as a badge.

// FlapLine is the thread's line for the first time the alert fires again within the cooldown of its card recovering:
// "Checkout  Flapping: fired again 2 min after recovering".
func FlapLine(title string, after time.Duration) ThreadLine {
	return ThreadLine{Text: threadTitle(title) + "Flapping: fired again " + duration(after) + " after recovering", Icon: "Warning", Color: "Warning"}
}

// FlapEndLine is the thread's line for a card that flapped and stayed healthy past the cooldown: "Checkout  Recovered
// after flapping 3 times in 12 min".
func FlapEndLine(title string, times int, span time.Duration) ThreadLine {
	count := strconv.Itoa(times) + " times"
	if times == 1 {
		count = "once"
	}
	return ThreadLine{Text: threadTitle(title) + "Recovered after flapping " + count + " in " + duration(max(span, time.Minute)),
		Icon: "CheckmarkCircle", Color: "Good"}
}

// FlapBadge is the card's badge for an alert that flapped: "Flapping · 3×".
func FlapBadge(times int) string { return "Flapping · " + strconv.Itoa(times) + "×" }

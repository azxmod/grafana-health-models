package sdklog

import (
	"context"
	"log/slog"
	"testing"
)

func TestAttributesBecomeKeyValuePairs(t *testing.T) {
	var got []any
	got = appendAttr(got, "", slog.String("model", "shop"))
	got = appendAttr(got, "", slog.Group("card", slog.Int("rev", 3), slog.Group("team", slog.String("id", "7"))))
	got = appendAttr(got, "x.", slog.Attr{})
	want := []any{"model", "shop", "card.rev", int64(3), "card.team.id", "7"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestTheHandlerLogsWithoutPanicking(t *testing.T) {
	l := slog.New(Handler{}).With("a", 1).WithGroup("g")
	l.InfoContext(context.Background(), "hello", "b", 2)
	l.Debug("debug")
	l.Error("boom", slog.Any("error", context.Canceled))
}

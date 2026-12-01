// Package sdklog sends the standard library's log/slog, which the engine logs with, to the Grafana plugin SDK's logger,
// so the plugin's logs reach Grafana as before. Each process (cmd/app, cmd/datasource) calls Use once at start.
//
// Must not import: the app's other packages.
package sdklog

import (
	"context"
	"log/slog"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
)

// Use makes the SDK's logger slog's default.
func Use() { slog.SetDefault(slog.New(Handler{})) }

// Handler is a slog.Handler that writes each record through the SDK's logger (with the record's context, so the SDK
// adds what it knows of the request), its attributes as the logger's key/value pairs: a group's keys as
// "group.key".
type Handler struct {
	attrs  []any
	prefix string
}

func (h Handler) logger(ctx context.Context) log.Logger {
	l := log.DefaultLogger
	if ctx != nil {
		l = l.FromContext(ctx)
	}
	return l
}

// Enabled follows the SDK logger's level.
func (h Handler) Enabled(_ context.Context, level slog.Level) bool {
	lvl := log.DefaultLogger.Level()
	switch {
	case level >= slog.LevelError:
		return lvl <= log.Error
	case level >= slog.LevelWarn:
		return lvl <= log.Warn
	case level >= slog.LevelInfo:
		return lvl <= log.Info
	default:
		return lvl <= log.Debug
	}
}

func (h Handler) Handle(ctx context.Context, r slog.Record) error {
	args := append([]any{}, h.attrs...)
	r.Attrs(func(a slog.Attr) bool {
		args = appendAttr(args, h.prefix, a)
		return true
	})
	l := h.logger(ctx)
	switch {
	case r.Level >= slog.LevelError:
		l.Error(r.Message, args...)
	case r.Level >= slog.LevelWarn:
		l.Warn(r.Message, args...)
	case r.Level >= slog.LevelInfo:
		l.Info(r.Message, args...)
	default:
		l.Debug(r.Message, args...)
	}
	return nil
}

func (h Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := Handler{attrs: append([]any{}, h.attrs...), prefix: h.prefix}
	for _, a := range attrs {
		next.attrs = appendAttr(next.attrs, h.prefix, a)
	}
	return next
}

func (h Handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return Handler{attrs: h.attrs, prefix: h.prefix + name + "."}
}

func appendAttr(args []any, prefix string, a slog.Attr) []any {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return args
	}
	if a.Value.Kind() == slog.KindGroup {
		p := prefix
		if a.Key != "" {
			p += a.Key + "."
		}
		for _, g := range a.Value.Group() {
			args = appendAttr(args, p, g)
		}
		return args
	}
	return append(args, prefix+a.Key, a.Value.Any())
}

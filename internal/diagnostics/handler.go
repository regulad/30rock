package diagnostics

import (
	"context"
	"log/slog"
	"runtime"

	"github.com/getsentry/sentry-go"
)

// Handler hands every record to next, and, while diagnostics are on, reports 30rock's own
// records at Info and above to Sentry, as srtrelay-sync-frontend's Handler does: an error as an
// error, and anything less as a breadcrumb. Each goes with its message and with its attributes
// that are numbers, durations or booleans: its strings and errors may hold paths or what the
// pipe or vMix answered, so they stay in the log. Other packages' records go only to the log.
func Handler(next slog.Handler) slog.Handler {
	return &handler{next: next}
}

type handler struct {
	next slog.Handler
	// attrs are the logger's own attributes, which its records' join.
	attrs []slog.Attr
}

func (h *handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &handler{next: h.next.WithAttrs(attrs), attrs: append(h.attrs[:len(h.attrs):len(h.attrs)], attrs...)}
}

func (h *handler) WithGroup(name string) slog.Handler {
	return &handler{next: h.next.WithGroup(name), attrs: h.attrs}
}

func (h *handler) Handle(ctx context.Context, r slog.Record) error {
	err := h.next.Handle(ctx, r)
	if on.Load() && r.Level >= slog.LevelInfo && ours(caller(r.PC)) {
		h.report(r)
	}
	return err
}

// caller names the function that made a record, from its PC. The PC is a return address, as
// runtime.Callers gives it, so runtime.CallersFrames resolves it, as slog's own Record.Source
// does: runtime.FuncForPC can't account for inlining or the return address's adjustment
// (runtime.Callers' documentation), and named log/slog.Default for a call to slog.Info that was
// inlined, in srtrelay-sync-frontend.
func caller(pc uintptr) string {
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	return frame.Function
}

// report reports one of 30rock's own records.
func (h *handler) report(r slog.Record) {
	data := map[string]any{}
	add := func(a slog.Attr) {
		switch v := a.Value.Resolve(); v.Kind() {
		case slog.KindInt64, slog.KindUint64, slog.KindFloat64, slog.KindBool:
			data[a.Key] = v.Any()
		case slog.KindDuration:
			data[a.Key] = v.Duration().String()
		}
	}
	for _, a := range h.attrs {
		add(a)
	}
	r.Attrs(func(a slog.Attr) bool {
		add(a)
		return true
	})
	if r.Level < slog.LevelError {
		sentry.AddBreadcrumb(&sentry.Breadcrumb{Category: "log", Level: level(r.Level), Message: r.Message, Data: data, Timestamp: r.Time})
		return
	}
	// A hub of its own, so that its scope is this event's alone.
	hub := sentry.CurrentHub().Clone()
	hub.ConfigureScope(func(scope *sentry.Scope) {
		scope.SetLevel(sentry.LevelError)
		if len(data) > 0 {
			scope.SetContext("log", data)
		}
	})
	hub.CaptureMessage(r.Message)
}

func level(l slog.Level) sentry.Level {
	switch {
	case l >= slog.LevelError:
		return sentry.LevelError
	case l >= slog.LevelWarn:
		return sentry.LevelWarning
	}
	return sentry.LevelInfo
}

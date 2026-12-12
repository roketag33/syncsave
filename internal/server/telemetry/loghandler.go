package telemetry

import (
	"context"
	"errors"
	"log/slog"
	"slices"
)

// reportedAttrs are the log attributes passed to GlitchTip as tags; no
// other attribute leaves the Service, so a value that should stay in the
// logs never reaches a third service by accident.
var reportedAttrs = []string{"component", "request_id", "command", "code", "method"}

// LogHandler passes every record to next and, for each record at error
// level, counts an internal error and sends it to the reporter of the
// project syncsave-server (E02-REQ-61): handler panics and the internal
// errors of /v1 and of the page are all logged at error level. The message
// and its "error" attribute pass through ScrubPaths first.
type LogHandler struct {
	next     slog.Handler
	reporter *Reporter
	metrics  *Metrics
	attrs    []slog.Attr
}

// NewLogHandler wraps next. A nil reporter and nil metrics leave the
// records unchanged.
func NewLogHandler(next slog.Handler, reporter *Reporter, metrics *Metrics) *LogHandler {
	return &LogHandler{next: next, reporter: reporter, metrics: metrics}
}

// Enabled implements slog.Handler.
func (h *LogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

// Handle implements slog.Handler.
func (h *LogHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		h.metrics.IncInternalError()
		if h.reporter.Enabled() {
			tags := map[string]string{}
			text := r.Message
			collect := func(a slog.Attr) bool {
				if a.Key == "error" {
					text += ": " + a.Value.String()
				} else if slices.Contains(reportedAttrs, a.Key) {
					tags[a.Key] = a.Value.String()
				}
				return true
			}
			for _, a := range h.attrs {
				collect(a)
			}
			r.Attrs(collect)
			h.reporter.Capture(errors.New(ScrubPaths(text)), tags)
		}
	}
	return h.next.Handle(ctx, r)
}

// WithAttrs implements slog.Handler.
func (h *LogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &LogHandler{
		next:     h.next.WithAttrs(attrs),
		reporter: h.reporter,
		metrics:  h.metrics,
		attrs:    append(slices.Clip(h.attrs), attrs...),
	}
}

// WithGroup implements slog.Handler.
func (h *LogHandler) WithGroup(name string) slog.Handler {
	return &LogHandler{next: h.next.WithGroup(name), reporter: h.reporter, metrics: h.metrics, attrs: h.attrs}
}

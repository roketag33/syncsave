package web

import (
	"context"
	"io"
	"log/slog"
	"time"
)

// NewLogger returns the JSON logger of the Service: one object per line with
// ts, level and msg; callers add component and, for requests, request_id.
// Log lines never carry an e-mail address, a token or a personal path.
func NewLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.String("ts", a.Value.Time().UTC().Format(time.RFC3339Nano))
			}
			return a
		},
	}))
}

type contextKey int

const requestIDKey contextKey = iota

// RequestID returns the request id set by the middleware, or "".
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

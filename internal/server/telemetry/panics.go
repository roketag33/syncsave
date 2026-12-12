package telemetry

import (
	"fmt"
	"log/slog"
	"net/http"
)

// LogPanics logs at error level, through log, a panic that next did not
// recover, then aborts the response with http.ErrAbortHandler. With the
// LogHandler behind log, the panic is counted and sent to GlitchTip
// (E02-REQ-61) instead of reaching only the ErrorLog of http.Server. A nil
// log returns next.
func LogPanics(log *slog.Logger, next http.Handler) http.Handler {
	if log == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v != http.ErrAbortHandler {
				log.ErrorContext(r.Context(), "panic",
					slog.String("method", r.Method),
					slog.String("error", fmt.Sprint(v)),
				)
			}
			panic(http.ErrAbortHandler)
		}()
		next.ServeHTTP(w, r)
	})
}

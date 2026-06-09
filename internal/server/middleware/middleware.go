package middleware

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

// RequestID adds X-Request-ID (reuse chi's if present).
func RequestID(next http.Handler) http.Handler {
	return middleware.RequestID(next)
}

// Logger wraps chi request logger.
func Logger(next http.Handler) http.Handler {
	return middleware.Logger(next)
}

// Recoverer recovers panics into 500 JSON.
func Recoverer(next http.Handler) http.Handler {
	return middleware.Recoverer(next)
}

type ctxKey string

const requestIDKey ctxKey = "sap-request-id"

// GetRequestID returns the request ID from context.
func GetRequestID(ctx context.Context) string {
	if id, ok := ctx.Value(requestIDKey).(string); ok {
		return id
	}
	return ""
}

// EnsureRequestID guarantees a UUID in context for handlers.
func EnsureRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := middleware.GetReqID(r.Context())
		if id == "" {
			id = uuid.New().String()
		}
		ctx := context.WithValue(r.Context(), requestIDKey, id)
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

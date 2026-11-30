package api

import (
	"net/http"
	"strings"
)

// ParseCORSOrigins splits a comma-separated list of exact origins.
// Spaces around each origin are trimmed. Empty input returns nil.
func ParseCORSOrigins(raw string) []string {
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		origin := strings.TrimSpace(part)
		if origin == "" {
			continue
		}
		origins = append(origins, origin)
	}
	if len(origins) == 0 {
		return nil
	}
	return origins
}

// WithCORS returns next when origins is empty.
// A listed Origin is reflected in Access-Control-Allow-Origin.
// OPTIONS returns 204 and does not call next.
func WithCORS(next http.Handler, origins []string) http.Handler {
	allowed := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		if origin == "" {
			continue
		}
		allowed[origin] = struct{}{}
	}
	if len(allowed) == 0 {
		return next
	}
	return corsHandler{next: next, allowed: allowed}
}

type corsHandler struct {
	next    http.Handler
	allowed map[string]struct{}
}

func (h corsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if _, ok := h.allowed[origin]; !ok {
		h.next.ServeHTTP(w, r)
		return
	}
	header := w.Header()
	header.Set("Access-Control-Allow-Origin", origin)
	header.Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	header.Add("Vary", "Origin")
	if requested := r.Header.Get("Access-Control-Request-Headers"); requested != "" {
		header.Set("Access-Control-Allow-Headers", requested)
		header.Add("Vary", "Access-Control-Request-Headers")
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	h.next.ServeHTTP(w, r)
}

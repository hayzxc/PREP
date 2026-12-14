package platform

import (
	"net/http"
	"strings"
)

var errBadOrigin = NewError(http.StatusForbidden, "forbidden", "Asal permintaan tidak diizinkan.")

func RequireOrigin(appOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if needsOriginCheck(r) && !originAllowed(r.Header.Values("Origin"), appOrigin) {
				WriteError(w, r, errBadOrigin)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func needsOriginCheck(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return IsWebSocketUpgrade(r)
	default:
		return true
	}
}

func originAllowed(values []string, appOrigin string) bool {
	if appOrigin == "" || len(values) != 1 {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(values[0]), appOrigin)
}

func IsWebSocketUpgrade(r *http.Request) bool {
	return headerHasToken(r.Header, "Connection", "upgrade") && headerHasToken(r.Header, "Upgrade", "websocket")
}

func headerHasToken(h http.Header, name, token string) bool {
	for _, v := range h.Values(name) {
		for part := range strings.SplitSeq(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

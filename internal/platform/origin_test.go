package platform_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
)

func originHandler() http.Handler {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	return platform.RequireOrigin(apitest.Origin)(ok)
}

func TestRequireOrigin_MutationWithWrongOriginRejected(t *testing.T) {
	cases := []struct {
		name    string
		method  string
		origins []string
		upgrade bool
		want    int
	}{
		{name: "post wrong origin", method: http.MethodPost, origins: []string{"https://evil.test"}, want: http.StatusForbidden},
		{name: "patch wrong origin", method: http.MethodPatch, origins: []string{"https://evil.test"}, want: http.StatusForbidden},
		{name: "delete wrong origin", method: http.MethodDelete, origins: []string{"https://evil.test"}, want: http.StatusForbidden},
		{name: "put missing origin", method: http.MethodPut, want: http.StatusForbidden},
		{name: "post null origin", method: http.MethodPost, origins: []string{"null"}, want: http.StatusForbidden},
		{name: "post two origins", method: http.MethodPost, origins: []string{apitest.Origin, "https://evil.test"}, want: http.StatusForbidden},
		{name: "post same origin", method: http.MethodPost, origins: []string{apitest.Origin}, want: http.StatusNoContent},
		{name: "get without origin", method: http.MethodGet, want: http.StatusNoContent},
		{name: "websocket wrong origin", method: http.MethodGet, origins: []string{"https://evil.test"}, upgrade: true, want: http.StatusForbidden},
		{name: "websocket missing origin", method: http.MethodGet, upgrade: true, want: http.StatusForbidden},
		{name: "websocket same origin", method: http.MethodGet, origins: []string{apitest.Origin}, upgrade: true, want: http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tc.method, "/api/v1/x", nil)
			for _, o := range tc.origins {
				req.Header.Add("Origin", o)
			}
			if tc.upgrade {
				req.Header.Set("Connection", "keep-alive, Upgrade")
				req.Header.Set("Upgrade", "websocket")
			}
			rec := apitest.Serve(t, originHandler(), req)
			if tc.want == http.StatusForbidden {
				apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
				return
			}
			apitest.RequireStatus(t, rec, tc.want)
		})
	}
}

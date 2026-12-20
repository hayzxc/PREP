package platform_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"inventaris-kantor.local/internal/platform"
	"inventaris-kantor.local/internal/platform/apitest"
)

type sample struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func decodeHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var s sample
		if err := platform.DecodeJSON(w, r, &s); err != nil {
			platform.WriteError(w, r, err)
			return
		}
		platform.WriteJSON(w, r, http.StatusOK, s)
	})
}

func TestDecodeJSON_ValidationError(t *testing.T) {
	cases := map[string]string{
		"unknown field": `{"name":"a","extra":1}`,
		"wrong type":    `{"count":"x"}`,
		"syntax":        `{"name":`,
		"empty":         ``,
		"nul character": `{"name":"a\u0000b"}`,
		"trailing data": `{"name":"a"} {"name":"b"}`,
		"too large":     `{"name":"` + strings.Repeat("a", 1<<20) + `"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := apitest.Do(t, decodeHandler(), http.MethodPost, "/", body)
			apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
		})
	}
}

func TestDecodeJSON_RequiresJSONContentType(t *testing.T) {
	req := apitest.NewRequest(t, http.MethodPost, "/", `{"name":"a"}`)
	req.Header.Set("Content-Type", "text/plain")
	apitest.RequireError(t, apitest.Serve(t, decodeHandler(), req), http.StatusBadRequest, "validation_error")
}

func TestDecodeJSON_Accepts(t *testing.T) {
	req := apitest.NewRequest(t, http.MethodPost, "/", `{"name":"a","count":2}`)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	rec := apitest.Serve(t, decodeHandler(), req)
	apitest.RequireStatus(t, rec, http.StatusOK)
	if got := apitest.Decode[sample](t, rec); got != (sample{Name: "a", Count: 2}) {
		t.Fatalf("decoded = %+v", got)
	}
}

func TestWriteError_Format(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{platform.ErrForbidden, http.StatusForbidden, "forbidden"},
		{platform.ErrNotFound, http.StatusNotFound, "not_found"},
		{platform.ErrRateLimited, http.StatusTooManyRequests, "rate_limited"},
		{platform.ErrInvalidTransition, http.StatusConflict, "invalid_transition"},
		{platform.ErrFileTooLarge, http.StatusRequestEntityTooLarge, "file_too_large"},
		{platform.ErrFileRejected, http.StatusUnprocessableEntity, "file_rejected"},
		{platform.ErrScannerUnavailable, http.StatusServiceUnavailable, "scanner_unavailable"},
		{errors.Join(errors.New("wrapped"), platform.Validation("Salah.")), http.StatusBadRequest, "validation_error"},
		{errors.New("database exploded"), http.StatusInternalServerError, "internal_error"},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			rec := httptest.NewRecorder()
			platform.WriteError(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil), tc.err)
			apitest.RequireError(t, rec, tc.status, tc.code)
			if strings.Contains(rec.Body.String(), "exploded") {
				t.Fatalf("internal error detail leaked: %s", rec.Body.String())
			}
		})
	}
}

func TestDecodeJSON_AcceptsEscapedBackslashBeforeZeros(t *testing.T) {
	rec := apitest.Do(t, decodeHandler(), http.MethodPost, "/", map[string]any{"name": `a\u0000b`})
	apitest.RequireStatus(t, rec, http.StatusOK)
}

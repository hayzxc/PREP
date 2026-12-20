package platform

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
)

type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	return e.Code + ": " + e.Message
}

func NewError(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func Validation(message string) *Error {
	return NewError(http.StatusBadRequest, "validation_error", message)
}

var (
	ErrUnauthenticated    = NewError(http.StatusUnauthorized, "unauthenticated", "Silakan masuk terlebih dahulu.")
	ErrForbidden          = NewError(http.StatusForbidden, "forbidden", "Anda tidak punya izin untuk aksi ini.")
	ErrNotFound           = NewError(http.StatusNotFound, "not_found", "Data tidak ditemukan.")
	ErrInvalidTransition  = NewError(http.StatusConflict, "invalid_transition", "Status tidak bisa diubah.")
	ErrFileTooLarge       = NewError(http.StatusRequestEntityTooLarge, "file_too_large", "Ukuran file melebihi batas.")
	ErrFileRejected       = NewError(http.StatusUnprocessableEntity, "file_rejected", "File ditolak.")
	ErrRateLimited        = NewError(http.StatusTooManyRequests, "rate_limited", "Terlalu banyak percobaan. Coba lagi nanti.")
	ErrScannerUnavailable = NewError(http.StatusServiceUnavailable, "scanner_unavailable", "Pemindai virus tidak bisa dihubungi. Coba lagi nanti.")
	errInternal           = NewError(http.StatusInternalServerError, "internal_error", "Terjadi kesalahan pada server.")
	errMethodNotAllowed   = NewError(http.StatusMethodNotAllowed, "method_not_allowed", "Metode tidak didukung.")
)

type errorBody struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		apiErr = errInternal
	}
	WriteJSON(w, r, apiErr.Status, errorBody{Error: errorPayload{Code: apiErr.Code, Message: apiErr.Message}})
}

func WriteJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		slog.ErrorContext(r.Context(), "encode response", "path", r.URL.Path, "error", err)
		status = http.StatusInternalServerError
		body = []byte(`{"error":{"code":"internal_error","message":"Terjadi kesalahan pada server."}}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if _, err := w.Write(append(body, '\n')); err != nil {
		slog.DebugContext(r.Context(), "write response", "path", r.URL.Path, "error", err)
	}
}

func NotFoundHandler(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, ErrNotFound)
}

func MethodNotAllowedHandler(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, errMethodNotAllowed)
}

const maxJSONBody = 1 << 20

func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return Validation("Content-Type harus application/json.")
	}
	var raw bytes.Buffer
	dec := json.NewDecoder(io.TeeReader(http.MaxBytesReader(w, r.Body, maxJSONBody), &raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return decodeError(err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return Validation("Body harus berisi satu objek JSON.")
	}
	return rejectNUL(raw.Bytes())
}

// rejectNUL exists because PostgreSQL text columns cannot store U+0000.
func rejectNUL(body []byte) error {
	if !bytes.Contains(body, []byte(`\u0000`)) {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	for {
		token, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return decodeError(err)
		}
		if text, ok := token.(string); ok && strings.ContainsRune(text, 0) {
			return Validation("Teks berisi karakter yang tidak didukung.")
		}
	}
}

func decodeError(err error) *Error {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var maxErr *http.MaxBytesError
	switch {
	case errors.As(err, &maxErr):
		return Validation("Body terlalu besar.")
	case errors.As(err, &typeErr) && typeErr.Field != "":
		return Validation(fmt.Sprintf("Tipe data field %s salah.", typeErr.Field))
	case errors.As(err, &syntaxErr), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return Validation("Format JSON tidak valid.")
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return Validation(fmt.Sprintf("Field %s tidak dikenal.", strings.TrimPrefix(err.Error(), "json: unknown field ")))
	default:
		return Validation("Isi JSON tidak valid.")
	}
}

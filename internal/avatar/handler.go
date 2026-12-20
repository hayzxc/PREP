package avatar

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"inventaris-kantor.local/internal/platform"
)

const formOverhead = 64 << 10

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Routes(r chi.Router) {
	r.Post("/me/avatar", h.upload)
	r.Delete("/me/avatar", h.remove)
	r.Get("/users/{id}/avatar", h.show)
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	raw, err := readPhoto(w, r)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	result, err := h.svc.Set(r.Context(), actor, raw)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, result)
}

func readPhoto(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBytes+formOverhead)
	form, err := r.MultipartReader()
	if err != nil {
		return nil, platform.Validation("Content-Type harus multipart/form-data.")
	}
	part, err := form.NextPart()
	if err != nil {
		return nil, uploadError(err)
	}
	if part.FormName() != "file" || part.FileName() == "" {
		return nil, platform.Validation("Field file harus berisi foto.")
	}
	raw, err := io.ReadAll(io.LimitReader(part, MaxBytes+1))
	if err != nil {
		return nil, uploadError(err)
	}
	if len(raw) > MaxBytes {
		return nil, platform.ErrFileTooLarge
	}
	return raw, nil
}

func uploadError(err error) error {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return platform.ErrFileTooLarge
	}
	return platform.Validation("Format multipart tidak valid.")
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	if err := h.svc.Remove(r.Context(), actor); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func closeBody(ctx context.Context, body io.Closer) {
	if err := body.Close(); err != nil {
		slog.ErrorContext(ctx, "close avatar", "error", err)
	}
}

func (h *Handler) show(w http.ResponseWriter, r *http.Request) {
	if _, ok := platform.ActorFrom(r.Context()); !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	userID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		platform.WriteError(w, r, platform.ErrNotFound)
		return
	}
	body, err := h.svc.Open(r.Context(), userID)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	defer closeBody(r.Context(), body)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	if _, err := io.Copy(w, body); err != nil {
		slog.WarnContext(r.Context(), "send avatar", "error", err)
	}
}

package task

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"inventaris-kantor.local/internal/platform"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Routes(r chi.Router) {
	r.Get("/tasks", h.list)
	r.Post("/tasks", h.create)
	r.Get("/tasks/{id}", h.get)
	r.Patch("/tasks/{id}", h.update)
	r.Patch("/tasks/{id}/assignees/{userId}", h.updateStatus)
	r.Post("/tasks/{id}/comments", h.addComment)
}

type listResponse struct {
	Items []Task `json:"items"`
}

type commentRequest struct {
	Body string `json:"body"`
}

func pathUUID(r *http.Request, name string) uuid.UUID {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil
	}
	return id
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	items, err := h.svc.List(r.Context(), actor, r.URL.Query().Get("scope"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, listResponse{Items: items})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var in CreateInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	t, err := h.svc.Create(r.Context(), actor, in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusCreated, t)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	d, err := h.svc.Get(r.Context(), actor, pathUUID(r, "id"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, d)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var in UpdateInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	t, err := h.svc.Update(r.Context(), actor, pathUUID(r, "id"), in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, t)
}

func (h *Handler) updateStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var in StatusInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	a, err := h.svc.UpdateStatus(r.Context(), actor, pathUUID(r, "id"), pathUUID(r, "userId"), in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, a)
}

func (h *Handler) addComment(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var req commentRequest
	if err := platform.DecodeJSON(w, r, &req); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	c, err := h.svc.AddComment(r.Context(), actor, pathUUID(r, "id"), req.Body)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusCreated, c)
}

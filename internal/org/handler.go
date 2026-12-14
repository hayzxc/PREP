package org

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
	r.Get("/divisions", h.listDivisions)
	r.Post("/divisions", h.createDivision)
	r.Patch("/divisions/{id}", h.renameDivision)
	r.Get("/users", h.listUsers)
	r.Post("/users", h.createUser)
	r.Patch("/users/{id}", h.updateUser)
}

type listResponse[T any] struct {
	Items []T `json:"items"`
}

type divisionRequest struct {
	Name string `json:"name"`
}

func pathID(r *http.Request) uuid.UUID {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil
	}
	return id
}

func (h *Handler) listDivisions(w http.ResponseWriter, r *http.Request) {
	if _, ok := platform.ActorFrom(r.Context()); !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	items, err := h.svc.ListDivisions(r.Context())
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, listResponse[Division]{Items: items})
}

func (h *Handler) createDivision(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var req divisionRequest
	if err := platform.DecodeJSON(w, r, &req); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	div, err := h.svc.CreateDivision(r.Context(), actor, req.Name)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusCreated, div)
}

func (h *Handler) renameDivision(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var req divisionRequest
	if err := platform.DecodeJSON(w, r, &req); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	div, err := h.svc.RenameDivision(r.Context(), actor, pathID(r), req.Name)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, div)
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	items, err := h.svc.ListUsers(r.Context(), actor, r.URL.Query().Get("division_id"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, listResponse[User]{Items: items})
}

func (h *Handler) createUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var in CreateUserInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	user, err := h.svc.CreateUser(r.Context(), actor, in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusCreated, user)
}

func (h *Handler) updateUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var in UpdateUserInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	user, err := h.svc.UpdateUser(r.Context(), actor, pathID(r), in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, user)
}

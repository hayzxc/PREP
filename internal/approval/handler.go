package approval

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Routes(r chi.Router) {
	r.Get("/approvals", respond(http.StatusOK, h.list))
	r.Post("/approvals", respond(http.StatusCreated, h.create))
	r.Get("/approvals/{id}", respond(http.StatusOK, h.get))
	r.Post("/approvals/{id}/decision", respond(http.StatusOK, h.decide))
	r.Post("/approvals/{id}/cancel", respond(http.StatusOK, h.cancel))
}

type endpoint func(w http.ResponseWriter, r *http.Request, actor contract.Actor) (any, error)

func respond(status int, fn endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := platform.ActorFrom(r.Context())
		if !ok {
			platform.WriteError(w, r, platform.ErrUnauthenticated)
			return
		}
		body, err := fn(w, r, actor)
		if err != nil {
			platform.WriteError(w, r, err)
			return
		}
		platform.WriteJSON(w, r, status, body)
	}
}

func pathID(r *http.Request) uuid.UUID {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil
	}
	return id
}

func (h *Handler) list(_ http.ResponseWriter, r *http.Request, actor contract.Actor) (any, error) {
	query := r.URL.Query()
	return h.svc.List(r.Context(), actor, query.Get("scope"), query.Get("before"))
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request, actor contract.Actor) (any, error) {
	var in CreateInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		return nil, err
	}
	return h.svc.Create(r.Context(), actor, in)
}

func (h *Handler) get(_ http.ResponseWriter, r *http.Request, actor contract.Actor) (any, error) {
	return h.svc.Get(r.Context(), actor, pathID(r))
}

func (h *Handler) decide(w http.ResponseWriter, r *http.Request, actor contract.Actor) (any, error) {
	var in DecisionInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		return nil, err
	}
	return h.svc.Decide(r.Context(), actor, pathID(r), in)
}

func (h *Handler) cancel(_ http.ResponseWriter, r *http.Request, actor contract.Actor) (any, error) {
	return h.svc.Cancel(r.Context(), actor, pathID(r))
}

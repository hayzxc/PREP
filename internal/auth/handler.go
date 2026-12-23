package auth

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform"
)

type Handler struct {
	svc        *Service
	trustProxy bool
	publisher  contract.Publisher
}

func NewHandler(svc *Service, trustProxy bool, publisher contract.Publisher) *Handler {
	return &Handler{svc: svc, trustProxy: trustProxy, publisher: publisher}
}

func (h *Handler) Routes(r chi.Router) {
	r.Post("/auth/login", h.login)
	r.Group(func(r chi.Router) {
		r.Use(platform.RequireSession(h.svc.ResolveSession))
		r.Post("/auth/logout", h.logout)
		r.Get("/me", h.me)
		r.Post("/me/password", h.changePassword)
	})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := platform.DecodeJSON(w, r, &req); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	res, err := h.svc.Login(r.Context(), req.Email, req.Password, platform.ClientIP(r, h.trustProxy))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.SetSessionCookie(w, res.Token, res.ExpiresAt)
	platform.WriteJSON(w, r, http.StatusOK, res.Profile)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	token, ok := platform.SessionToken(r)
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	if err := h.svc.Logout(r.Context(), token); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	if actor, ok := platform.ActorFrom(r.Context()); ok {
		h.publisher.DisconnectSession(actor.SessionID)
	}
	platform.ClearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	profile, err := h.svc.Me(r.Context(), actor)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, profile)
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var req changePasswordRequest
	if err := platform.DecodeJSON(w, r, &req); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	ip := platform.ClientIP(r, h.trustProxy)
	revoked, err := h.svc.ChangePassword(r.Context(), actor, req.CurrentPassword, req.NewPassword, ip)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	for _, sessionID := range revoked {
		h.publisher.DisconnectSession(sessionID)
	}
	w.WriteHeader(http.StatusNoContent)
}

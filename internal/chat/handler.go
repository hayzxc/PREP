package chat

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"inventaris-kantor.local/internal/platform"
)

const defaultSessionCheckInterval = 30 * time.Second

type Handler struct {
	svc                  *Service
	hub                  *Hub
	originPatterns       []string
	sessionCheckInterval time.Duration
}

type HandlerOption func(*Handler)

func WithSessionCheckInterval(d time.Duration) HandlerOption {
	return func(h *Handler) {
		if d > 0 {
			h.sessionCheckInterval = d
		}
	}
}

func NewHandler(svc *Service, hub *Hub, appOrigin string, opts ...HandlerOption) *Handler {
	h := &Handler{svc: svc, hub: hub, sessionCheckInterval: defaultSessionCheckInterval}
	if appOrigin != "" {
		h.originPatterns = []string{escapePattern(appOrigin)}
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// coder/websocket matches OriginPatterns with path.Match, so characters such as the
// brackets of an IPv6 host must be escaped to be compared literally.
func escapePattern(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(`*?[]\`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (h *Handler) Routes(r chi.Router) {
	r.Get("/conversations", h.listConversations)
	r.Post("/conversations", h.createConversation)
	r.Put("/conversations/{id}/members/{userId}", h.addMember)
	r.Delete("/conversations/{id}/members/{userId}", h.removeMember)
	r.Get("/conversations/{id}/messages", h.listMessages)
	r.Post("/conversations/{id}/messages", h.sendMessage)
	r.Post("/conversations/{id}/read", h.markRead)
	r.Get("/ws", h.serveWS)
}

type listResponse[T any] struct {
	Items []T `json:"items"`
}

type readRequest struct {
	LastReadMessageID int64 `json:"last_read_message_id"`
}

func pathUUID(r *http.Request, name string) uuid.UUID {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil
	}
	return id
}

func (h *Handler) listConversations(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	items, err := h.svc.ListConversations(r.Context(), actor, r.URL.Query().Get("scope"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, listResponse[Conversation]{Items: items})
}

func (h *Handler) createConversation(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var in CreateConversationInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	conv, created, err := h.svc.CreateConversation(r.Context(), actor, in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	platform.WriteJSON(w, r, status, conv)
}

func (h *Handler) addMember(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	if err := h.svc.AddMember(r.Context(), actor, pathUUID(r, "id"), pathUUID(r, "userId")); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	if err := h.svc.RemoveMember(r.Context(), actor, pathUUID(r, "id"), pathUUID(r, "userId")); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listMessages(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	query := r.URL.Query()
	page, err := h.svc.ListMessages(r.Context(), actor, pathUUID(r, "id"), query.Get("before"), query.Get("after"), query.Get("limit"))
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, page)
}

func (h *Handler) sendMessage(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var in SendMessageInput
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	msg, created, err := h.svc.SendMessage(r.Context(), actor, pathUUID(r, "id"), in)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	platform.WriteJSON(w, r, status, msg)
}

func (h *Handler) markRead(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	var in readRequest
	if err := platform.DecodeJSON(w, r, &in); err != nil {
		platform.WriteError(w, r, err)
		return
	}
	state, err := h.svc.MarkRead(r.Context(), actor, pathUUID(r, "id"), in.LastReadMessageID)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	platform.WriteJSON(w, r, http.StatusOK, state)
}

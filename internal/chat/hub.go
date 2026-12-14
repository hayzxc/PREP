package chat

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"

	"github.com/google/uuid"

	"inventaris-kantor.local/internal/contract"
)

const (
	EventMessageNew          = "message.new"
	EventMessageRead         = "message.read"
	EventTyping              = "typing"
	EventPresence            = "presence"
	EventConversationUpdated = "conversation.updated"

	clientBuffer = 64
)

type envelope struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type presenceData struct {
	UserID uuid.UUID `json:"user_id"`
	Online bool      `json:"online"`
}

type client struct {
	userID    uuid.UUID
	sessionID uuid.UUID
	send      chan []byte
	done      chan struct{}
	closeOnce sync.Once
}

func (c *client) close() {
	c.closeOnce.Do(func() { close(c.done) })
}

type Hub struct {
	mu      sync.Mutex
	clients map[uuid.UUID]map[*client]struct{}
}

var _ contract.Publisher = (*Hub)(nil)

func NewHub() *Hub {
	return &Hub{clients: map[uuid.UUID]map[*client]struct{}{}}
}

func encodeEvent(eventType string, data any) ([]byte, error) {
	return json.Marshal(envelope{Type: eventType, Data: data})
}

func (h *Hub) ToUsers(ctx context.Context, userIDs []uuid.UUID, eventType string, data any) {
	payload, err := encodeEvent(eventType, data)
	if err != nil {
		slog.ErrorContext(ctx, "encode websocket event", "type", eventType, "error", err)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	seen := make(map[uuid.UUID]struct{}, len(userIDs))
	for _, id := range userIDs {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		for c := range h.clients[id] {
			deliver(c, payload)
		}
	}
}

func (h *Hub) Disconnect(userID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients[userID] {
		c.close()
	}
}

func (h *Hub) DisconnectSession(sessionID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, set := range h.clients {
		for c := range set {
			if c.sessionID == sessionID {
				c.close()
			}
		}
	}
}

// A client that cannot keep up is closed instead of blocking the hub; it recovers
// missed messages through the "after" query once it reconnects.
func deliver(c *client, payload []byte) {
	select {
	case c.send <- payload:
	default:
		c.close()
	}
}

func (h *Hub) presenceLocked(ctx context.Context, userID uuid.UUID, online bool) {
	payload, err := encodeEvent(EventPresence, presenceData{UserID: userID, Online: online})
	if err != nil {
		slog.ErrorContext(ctx, "encode websocket event", "type", EventPresence, "error", err)
		return
	}
	for id, set := range h.clients {
		if id == userID {
			continue
		}
		for c := range set {
			deliver(c, payload)
		}
	}
}

func (h *Hub) register(ctx context.Context, userID, sessionID uuid.UUID) (*client, []uuid.UUID) {
	c := &client{userID: userID, sessionID: sessionID, send: make(chan []byte, clientBuffer), done: make(chan struct{})}
	h.mu.Lock()
	defer h.mu.Unlock()
	online := make([]uuid.UUID, 0, len(h.clients))
	for id := range h.clients {
		if id != userID {
			online = append(online, id)
		}
	}
	set, ok := h.clients[userID]
	if !ok {
		set = map[*client]struct{}{}
		h.clients[userID] = set
		h.presenceLocked(ctx, userID, true)
	}
	set[c] = struct{}{}
	return c, online
}

func (h *Hub) unregister(ctx context.Context, c *client) {
	c.close()
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.clients[c.userID]
	if _, ok := set[c]; !ok {
		return
	}
	delete(set, c)
	if len(set) == 0 {
		delete(h.clients, c.userID)
		h.presenceLocked(ctx, c.userID, false)
	}
}

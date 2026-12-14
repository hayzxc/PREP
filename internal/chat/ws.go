package chat

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"inventaris-kantor.local/internal/platform"
)

const (
	maxClientFrame  = 4096
	writeTimeout    = 10 * time.Second
	pingInterval    = 30 * time.Second
	typingThrottle  = time.Second
	closeKickedText = "connection closed by server"
)

type clientEvent struct {
	Type string `json:"type"`
	Data struct {
		ConversationID uuid.UUID `json:"conversation_id"`
	} `json:"data"`
}

func (h *Handler) serveWS(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	// Registering before the handshake completes guarantees that every broadcast made
	// after the client sees the upgrade reaches it, so a client that reconnects and then
	// fetches "after" cannot fall into a gap between the two.
	c, online := h.hub.register(ctx, actor.ID, actor.SessionID)
	defer h.hub.unregister(ctx, c)

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.originPatterns})
	if err != nil {
		slog.DebugContext(ctx, "websocket accept", "error", err)
		return
	}
	conn.SetReadLimit(maxClientFrame)

	var wg sync.WaitGroup
	wg.Go(func() {
		defer cancel()
		h.readLoop(ctx, conn, actor.ID)
	})
	h.writeLoop(ctx, conn, c, online)
	cancel()
	wg.Wait()
}

func (h *Handler) readLoop(ctx context.Context, conn *websocket.Conn, userID uuid.UUID) {
	lastTyping := map[uuid.UUID]time.Time{}
	for {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		var in clientEvent
		if err := json.Unmarshal(data, &in); err != nil {
			slog.DebugContext(ctx, "websocket client event", "user_id", userID, "error", err)
			continue
		}
		if in.Type != EventTyping || in.Data.ConversationID == uuid.Nil {
			continue
		}
		now := time.Now()
		if last, ok := lastTyping[in.Data.ConversationID]; ok && now.Sub(last) < typingThrottle {
			continue
		}
		lastTyping[in.Data.ConversationID] = now
		if err := h.svc.Typing(ctx, userID, in.Data.ConversationID); err != nil && !errors.Is(err, context.Canceled) {
			slog.ErrorContext(ctx, "websocket typing", "user_id", userID, "error", err)
		}
	}
}

func (h *Handler) writeLoop(ctx context.Context, conn *websocket.Conn, c *client, online []uuid.UUID) {
	for _, id := range online {
		payload, err := encodeEvent(EventPresence, presenceData{UserID: id, Online: true})
		if err != nil {
			slog.ErrorContext(ctx, "encode websocket event", "type", EventPresence, "error", err)
			closeNow(ctx, conn)
			return
		}
		if err := writeFrame(ctx, conn, payload); err != nil {
			closeNow(ctx, conn)
			return
		}
	}
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			closeNow(ctx, conn)
			return
		case <-c.done:
			if err := conn.Close(websocket.StatusPolicyViolation, closeKickedText); err != nil {
				slog.DebugContext(ctx, "websocket close", "error", err)
			}
			return
		case payload := <-c.send:
			if err := writeFrame(ctx, conn, payload); err != nil {
				closeNow(ctx, conn)
				return
			}
		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Ping(pingCtx)
			cancel()
			if err != nil {
				closeNow(ctx, conn)
				return
			}
		}
	}
}

func writeFrame(ctx context.Context, conn *websocket.Conn, payload []byte) error {
	writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return conn.Write(writeCtx, websocket.MessageText, payload)
}

func closeNow(ctx context.Context, conn *websocket.Conn) {
	if err := conn.CloseNow(); err != nil {
		slog.DebugContext(ctx, "websocket close", "error", err)
	}
}

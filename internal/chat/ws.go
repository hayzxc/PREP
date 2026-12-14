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
	maxClientFrame   = 4096
	writeTimeout     = 10 * time.Second
	typingThrottle   = time.Second
	typingMinGap     = 200 * time.Millisecond
	maxTypingTracked = 16
	closeKickedText  = "connection closed by server"
	closeSessionText = "session ended"
)

var errNotUpgrade = platform.Validation("Endpoint ini hanya menerima upgrade WebSocket.")

type clientEvent struct {
	Type string `json:"type"`
	Data struct {
		ConversationID uuid.UUID `json:"conversation_id"`
	} `json:"data"`
}

type wsSession struct {
	userID    uuid.UUID
	sessionID uuid.UUID
}

func (h *Handler) serveWS(w http.ResponseWriter, r *http.Request) {
	actor, ok := platform.ActorFrom(r.Context())
	if !ok {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}
	if !platform.IsWebSocketUpgrade(r) {
		platform.WriteError(w, r, errNotUpgrade)
		return
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		platform.WriteError(w, r, platform.ErrForbidden)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	// Registering before the handshake completes guarantees that every broadcast made
	// after the client sees the upgrade reaches it, so a client that reconnects and then
	// fetches "after" cannot fall into a gap between the two.
	c, online := h.hub.register(ctx, actor.ID, actor.SessionID)
	defer h.hub.unregister(ctx, c)

	// The session is checked again after registering: a revocation that committed between
	// the middleware lookup and the registration would otherwise miss this connection.
	sess := wsSession{userID: actor.ID, sessionID: actor.SessionID}
	expiresAt, valid, err := h.svc.sessionExpiry(ctx, sess)
	if err != nil {
		platform.WriteError(w, r, err)
		return
	}
	if !valid {
		platform.WriteError(w, r, platform.ErrUnauthenticated)
		return
	}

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
	h.writeLoop(ctx, conn, c, online, sess, expiresAt)
	cancel()
	wg.Wait()
}

type typingLimiter struct {
	last    map[uuid.UUID]time.Time
	lastAny time.Time
}

func newTypingLimiter() *typingLimiter {
	return &typingLimiter{last: map[uuid.UUID]time.Time{}}
}

func (l *typingLimiter) allow(conversationID uuid.UUID, now time.Time) bool {
	if !l.lastAny.IsZero() && now.Sub(l.lastAny) < typingMinGap {
		return false
	}
	if last, ok := l.last[conversationID]; ok && now.Sub(last) < typingThrottle {
		return false
	}
	if len(l.last) >= maxTypingTracked {
		for id, t := range l.last {
			if now.Sub(t) >= typingThrottle {
				delete(l.last, id)
			}
		}
		if len(l.last) >= maxTypingTracked {
			return false
		}
	}
	l.last[conversationID] = now
	l.lastAny = now
	return true
}

func (h *Handler) readLoop(ctx context.Context, conn *websocket.Conn, userID uuid.UUID) {
	limiter := newTypingLimiter()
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
		if !limiter.allow(in.Data.ConversationID, time.Now()) {
			continue
		}
		if err := h.svc.Typing(ctx, userID, in.Data.ConversationID); err != nil && !errors.Is(err, context.Canceled) {
			slog.ErrorContext(ctx, "websocket typing", "user_id", userID, "error", err)
		}
	}
}

func (h *Handler) writeLoop(ctx context.Context, conn *websocket.Conn, c *client, online []uuid.UUID, sess wsSession, expiresAt time.Time) {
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
	ticker := time.NewTicker(h.sessionCheckInterval)
	defer ticker.Stop()
	expiry := time.NewTimer(time.Until(expiresAt))
	defer expiry.Stop()
	for {
		select {
		case <-ctx.Done():
			closeNow(ctx, conn)
			return
		case <-c.done:
			closeWith(ctx, conn, websocket.StatusPolicyViolation, closeKickedText)
			return
		case payload := <-c.send:
			if err := writeFrame(ctx, conn, payload); err != nil {
				closeNow(ctx, conn)
				return
			}
		case <-expiry.C:
			next, ok := h.recheckSession(ctx, conn, sess)
			if !ok {
				return
			}
			expiry.Reset(time.Until(next))
		case <-ticker.C:
			if _, ok := h.recheckSession(ctx, conn, sess); !ok {
				return
			}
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

func (h *Handler) recheckSession(ctx context.Context, conn *websocket.Conn, sess wsSession) (time.Time, bool) {
	expiresAt, valid, err := h.svc.sessionExpiry(ctx, sess)
	if err != nil {
		slog.ErrorContext(ctx, "websocket session check", "user_id", sess.userID, "error", err)
		closeWith(ctx, conn, websocket.StatusTryAgainLater, closeSessionText)
		return time.Time{}, false
	}
	if !valid {
		closeWith(ctx, conn, websocket.StatusPolicyViolation, closeSessionText)
		return time.Time{}, false
	}
	return expiresAt, true
}

func writeFrame(ctx context.Context, conn *websocket.Conn, payload []byte) error {
	writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return conn.Write(writeCtx, websocket.MessageText, payload)
}

func closeWith(ctx context.Context, conn *websocket.Conn, code websocket.StatusCode, reason string) {
	if err := conn.Close(code, reason); err != nil {
		slog.DebugContext(ctx, "websocket close", "error", err)
	}
}

func closeNow(ctx context.Context, conn *websocket.Conn) {
	if err := conn.CloseNow(); err != nil {
		slog.DebugContext(ctx, "websocket close", "error", err)
	}
}

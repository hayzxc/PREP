package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"

	"inventaris-kantor.local/internal/chat"
	"inventaris-kantor.local/internal/file"
	"inventaris-kantor.local/internal/notify"
	"inventaris-kantor.local/internal/org"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/task"
)

const staffPhrase = "staff-rahasia"

type wsEnvelope struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

func dialWS(t *testing.T, srv *httptest.Server, cookie *http.Cookie) *websocket.Conn {
	t.Helper()
	header := http.Header{}
	header.Set("Origin", apitest.Origin)
	header.Set("Cookie", cookie.Name+"="+cookie.Value)
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/ws"
	conn, resp, err := websocket.Dial(t.Context(), url, &websocket.DialOptions{HTTPHeader: header})
	if resp != nil && resp.Body != nil {
		if cerr := resp.Body.Close(); cerr != nil {
			t.Errorf("close dial response: %v", cerr)
		}
	}
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.CloseNow(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Errorf("close websocket: %v", err)
		}
	})
	return conn
}

func waitEvent(t *testing.T, conn *websocket.Conn, eventType string) wsEnvelope {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		var ev wsEnvelope
		if err := wsjson.Read(ctx, conn, &ev); err != nil {
			t.Fatalf("waiting for %s: %v", eventType, err)
		}
		if ev.Type == eventType {
			return ev
		}
	}
}

func waitEvents(t *testing.T, conn *websocket.Conn, eventTypes ...string) {
	t.Helper()
	pending := map[string]bool{}
	for _, et := range eventTypes {
		pending[et] = true
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for len(pending) > 0 {
		var ev wsEnvelope
		if err := wsjson.Read(ctx, conn, &ev); err != nil {
			t.Fatalf("waiting for %v: %v", pending, err)
		}
		delete(pending, ev.Type)
	}
}

func waitClosed(t *testing.T, conn *websocket.Conn) websocket.StatusCode {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		var ev wsEnvelope
		err := wsjson.Read(ctx, conn, &ev)
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			t.Fatal("websocket was not closed")
		}
		return websocket.CloseStatus(err)
	}
}

func uploadToUser(t *testing.T, router http.Handler, cookie *http.Cookie, recipient uuid.UUID, name, content string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range map[string]string{"client_msg_id": uuid.NewString(), "recipient_ids": recipient.String()} {
		if err := w.WriteField(k, v); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		t.Fatalf("create file part: %v", err)
	}
	if _, err := io.WriteString(part, content); err != nil {
		t.Fatalf("write file part: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/files", &body)
	req.Header.Set("Origin", apitest.Origin)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(cookie)
	return apitest.Serve(t, router, req)
}

func findConversation(items []chat.Conversation, match func(chat.Conversation) bool) (chat.Conversation, bool) {
	for _, c := range items {
		if match(c) {
			return c, true
		}
	}
	return chat.Conversation{}, false
}

func TestIntegration_ModulesWiredEndToEnd(t *testing.T) {
	a := newApp(t)
	srv := httptest.NewServer(a.router)
	t.Cleanup(srv.Close)

	if _, err := a.run(t, "", map[string]string{"ADMIN_PASSWORD": "admin-rahasia-1"}, "create-admin", "-name", "Admin", "-email", "admin@kantor.test"); err != nil {
		t.Fatalf("create-admin: %v", err)
	}
	adminCookie := a.login(t, "admin@kantor.test", "admin-rahasia-1")

	rec := apitest.Do(t, a.router, http.MethodPost, "/api/v1/divisions", map[string]string{"name": "Operasional"}, adminCookie)
	apitest.RequireStatus(t, rec, http.StatusCreated)
	div := apitest.Decode[org.Division](t, rec)

	rec = apitest.Do(t, a.router, http.MethodGet, "/api/v1/conversations?scope=all", nil, adminCookie)
	apitest.RequireStatus(t, rec, http.StatusOK)
	channel, ok := findConversation(apitest.Decode[struct{ Items []chat.Conversation }](t, rec).Items, func(c chat.Conversation) bool {
		return c.IsDefault && c.DivisionID != nil && *c.DivisionID == div.ID
	})
	if !ok {
		t.Fatal("creating a division did not create its default channel")
	}

	newUser := func(name, email, phrase, role string) org.User {
		rec := apitest.Do(t, a.router, http.MethodPost, "/api/v1/users", map[string]any{
			"name": name, "email": email, "password": phrase, "role": role, "division_id": div.ID,
		}, adminCookie)
		apitest.RequireStatus(t, rec, http.StatusCreated)
		return apitest.Decode[org.User](t, rec)
	}
	head := newUser("Kepala", "kepala@kantor.test", headPhrase, "head")
	staff := newUser("Staf", "staf@kantor.test", staffPhrase, "staff")
	headCookie := a.login(t, "kepala@kantor.test", headPhrase)
	staffCookie := a.login(t, "staf@kantor.test", staffPhrase)

	rec = apitest.Do(t, a.router, http.MethodGet, "/api/v1/conversations", nil, staffCookie)
	apitest.RequireStatus(t, rec, http.StatusOK)
	if _, ok := findConversation(apitest.Decode[struct{ Items []chat.Conversation }](t, rec).Items, func(c chat.Conversation) bool { return c.ID == channel.ID }); !ok {
		t.Fatal("new staff is not a member of the division channel")
	}

	staffWS := dialWS(t, srv, staffCookie)
	headWS := dialWS(t, srv, headCookie)

	rec = apitest.Do(t, a.router, http.MethodPost, "/api/v1/tasks", map[string]any{"title": "Laporan bulanan", "assignee_ids": []uuid.UUID{staff.ID}}, headCookie)
	apitest.RequireStatus(t, rec, http.StatusCreated)
	created := apitest.Decode[task.Task](t, rec)
	if ev := waitEvent(t, staffWS, "task.assigned"); !strings.Contains(string(ev.Data), created.ID.String()) {
		t.Fatalf("task.assigned data = %s", ev.Data)
	}
	rec = apitest.Do(t, a.router, http.MethodGet, "/api/v1/notifications", nil, staffCookie)
	apitest.RequireStatus(t, rec, http.StatusOK)
	if items := apitest.Decode[notify.Page](t, rec).Items; len(items) != 1 || items[0].Type != "task.assigned" {
		t.Fatalf("staff notifications = %+v", items)
	}

	rec = uploadToUser(t, a.router, staffCookie, head.ID, "catatan.txt", "isi laporan")
	apitest.RequireStatus(t, rec, http.StatusCreated)
	uploaded := apitest.Decode[file.UploadResult](t, rec)
	waitEvents(t, headWS, "file.received", "message.new")

	rec = apitest.Do(t, a.router, http.MethodGet, "/api/v1/files/"+uploaded.File.ID.String()+"/download", nil, headCookie)
	apitest.RequireStatus(t, rec, http.StatusOK)
	if rec.Body.String() != "isi laporan" {
		t.Fatalf("downloaded body = %q", rec.Body.String())
	}
	apitest.RequireError(t, apitest.Do(t, a.router, http.MethodGet, "/api/v1/files/"+uploaded.File.ID.String()+"/download", nil, adminCookie), http.StatusNotFound, "not_found")

	rec = apitest.Do(t, a.router, http.MethodGet, "/api/v1/conversations", nil, headCookie)
	apitest.RequireStatus(t, rec, http.StatusOK)
	dm, ok := findConversation(apitest.Decode[struct{ Items []chat.Conversation }](t, rec).Items, func(c chat.Conversation) bool { return c.Type == "dm" })
	if !ok || dm.UnreadCount != 1 {
		t.Fatalf("head DM = %+v, found %v", dm, ok)
	}
	apitest.RequireError(t, apitest.Do(t, a.router, http.MethodGet, "/api/v1/conversations/"+dm.ID.String()+"/messages", nil, adminCookie), http.StatusNotFound, "not_found")

	apitest.RequireStatus(t, apitest.Do(t, a.router, http.MethodPost, "/api/v1/auth/logout", nil, staffCookie), http.StatusNoContent)
	if code := waitClosed(t, staffWS); code != websocket.StatusPolicyViolation {
		t.Fatalf("staff websocket close status = %d, want %d", code, websocket.StatusPolicyViolation)
	}
}

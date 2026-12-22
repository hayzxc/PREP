package notify_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/notify"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func (e *env) receiveFile(t *testing.T, owner contract.Actor, name string, recipients ...contract.Actor) uuid.UUID {
	t.Helper()
	id := uuid.New()
	e.exec(t, "insert into files (id, owner_id, original_name, storage_key, size_bytes, mime_type) values ($1, $2, $3, $4, 10, 'text/plain')",
		id, owner.ID, name, "key-"+id.String())
	ids := make([]uuid.UUID, 0, len(recipients))
	for _, r := range recipients {
		e.exec(t, "insert into file_recipients (file_id, user_id) values ($1, $2)", id, r.ID)
		ids = append(ids, r.ID)
	}
	payload := map[string]any{"file_id": id, "sender_id": owner.ID, "original_name": name}
	if err := e.svc.Notify(t.Context(), ids, notify.KindFileReceived, payload); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	return id
}

func (e *env) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func (e *env) payloads(t *testing.T, actor contract.Actor) ([]map[string]any, string) {
	t.Helper()
	rec := e.do(t, actor, http.MethodGet, "/notifications", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	page := apitest.Decode[notify.Page](t, rec)
	out := make([]map[string]any, 0, len(page.Items))
	for _, item := range page.Items {
		var payload map[string]any
		if err := json.Unmarshal(item.Payload, &payload); err != nil {
			t.Fatalf("payload %s: %v", item.Payload, err)
		}
		out = append(out, payload)
	}
	return out, rec.Body.String()
}

func requireRevokedPayload(t *testing.T, payload map[string]any, sender uuid.UUID) {
	t.Helper()
	if len(payload) != 2 || payload["sender_id"] != sender.String() || payload["revoked"] != true {
		t.Fatalf("payload = %v, want only sender_id %s and revoked true", payload, sender)
	}
}

func requireFilePayload(t *testing.T, payload map[string]any, fileID, sender uuid.UUID, name string) {
	t.Helper()
	if len(payload) != 3 || payload["file_id"] != fileID.String() || payload["sender_id"] != sender.String() || payload["original_name"] != name {
		t.Fatalf("payload = %v, want file %s named %s from %s", payload, fileID, name, sender)
	}
}

func TestListNotifications_MasksFileRevokedForRecipient(t *testing.T) {
	e := setup(t)
	owner := testdb.CreateUser(t, e.pool, contract.RoleAdmin, nil)
	fileID := e.receiveFile(t, owner, "rahasia.pdf", e.alice, e.bob)
	e.exec(t, "update file_recipients set revoked_at = now() where file_id = $1 and user_id = $2", fileID, e.alice.ID)

	alice, raw := e.payloads(t, e.alice)
	if len(alice) != 1 {
		t.Fatalf("alice has %d notifications, want 1", len(alice))
	}
	requireRevokedPayload(t, alice[0], owner.ID)
	if strings.Contains(raw, "rahasia.pdf") || strings.Contains(raw, fileID.String()) {
		t.Fatalf("revoked file leaked: %s", raw)
	}

	bob, _ := e.payloads(t, e.bob)
	if len(bob) != 1 {
		t.Fatalf("bob has %d notifications, want 1", len(bob))
	}
	requireFilePayload(t, bob[0], fileID, owner.ID, "rahasia.pdf")

	if n := testdb.Count(t, e.pool, "select count(*) from notifications where payload->>'original_name' = 'rahasia.pdf' and payload->>'file_id' = $1", fileID.String()); n != 2 {
		t.Fatalf("stored payloads = %d, want 2 unchanged", n)
	}
}

func TestListNotifications_MasksFileRevokedForEveryone(t *testing.T) {
	e := setup(t)
	owner := testdb.CreateUser(t, e.pool, contract.RoleAdmin, nil)
	kept := e.receiveFile(t, owner, "biasa.pdf", e.alice)
	revoked := e.receiveFile(t, owner, "rahasia.pdf", e.alice, e.bob)
	e.exec(t, "update files set revoked_at = now() where id = $1", revoked)

	alice, raw := e.payloads(t, e.alice)
	if len(alice) != 2 {
		t.Fatalf("alice has %d notifications, want 2", len(alice))
	}
	requireRevokedPayload(t, alice[0], owner.ID)
	requireFilePayload(t, alice[1], kept, owner.ID, "biasa.pdf")
	bob, bobRaw := e.payloads(t, e.bob)
	if len(bob) != 1 {
		t.Fatalf("bob has %d notifications, want 1", len(bob))
	}
	requireRevokedPayload(t, bob[0], owner.ID)
	for _, body := range []string{raw, bobRaw} {
		if strings.Contains(body, "rahasia.pdf") || strings.Contains(body, revoked.String()) {
			t.Fatalf("revoked file leaked: %s", body)
		}
	}
}

func TestListNotifications_MalformedFilePayloadKeepsList(t *testing.T) {
	e := setup(t)
	owner := testdb.CreateUser(t, e.pool, contract.RoleAdmin, nil)
	malformed := []string{
		`{"sender_id":"x"}`,
		`{"file_id":"bukan-uuid"}`,
		`{"file_id":7}`,
		`{"file_id":null}`,
		`[1]`,
		`"teks"`,
		`null`,
	}
	for _, raw := range malformed {
		e.exec(t, "insert into notifications (id, user_id, type, payload) values ($1, $2, $3, $4)", uuid.New(), e.alice.ID, notify.KindFileReceived, []byte(raw))
	}
	revoked := e.receiveFile(t, owner, "rahasia.pdf", e.alice)
	e.exec(t, "update files set revoked_at = now() where id = $1", revoked)

	rec := e.do(t, e.alice, http.MethodGet, "/notifications", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	page := apitest.Decode[notify.Page](t, rec)
	if len(page.Items) != len(malformed)+1 {
		t.Fatalf("items = %d, want %d", len(page.Items), len(malformed)+1)
	}
	if strings.Contains(rec.Body.String(), "rahasia.pdf") {
		t.Fatalf("revoked file leaked: %s", rec.Body.String())
	}
}

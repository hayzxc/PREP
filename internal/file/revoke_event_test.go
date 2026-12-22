package file_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform/apitest"
)

const eventRevoked = "file.revoked"

func (e *env) revokedEvents() []event {
	return slices.DeleteFunc(e.publisher.all(), func(ev event) bool { return ev.kind != eventRevoked })
}

func (e *env) requireRevokedEvent(t *testing.T, fileID uuid.UUID, want ...contract.Actor) {
	t.Helper()
	events := e.revokedEvents()
	if len(events) != 1 {
		t.Fatalf("file.revoked events = %d, want 1", len(events))
	}
	if got, wantData := toJSON(t, events[0].data), `{"file_id":"`+fileID.String()+`"}`; got != wantData {
		t.Fatalf("event data = %s, want %s", got, wantData)
	}
	wantIDs := make([]string, 0, len(want))
	for _, u := range want {
		wantIDs = append(wantIDs, u.ID.String())
	}
	got := make([]string, 0, len(events[0].userIDs))
	for _, id := range events[0].userIDs {
		got = append(got, id.String())
	}
	slices.Sort(wantIDs)
	slices.Sort(got)
	if !slices.Equal(got, wantIDs) {
		t.Fatalf("event users = %v, want %v", got, wantIDs)
	}
}

func (e *env) requireCommittedWhenPublished(t *testing.T, sql string, fileID uuid.UUID) {
	t.Helper()
	e.publisher.onSend = func() {
		if n := e.count(t, sql, fileID); n != 1 {
			t.Errorf("event sent before the revocation was committed")
		}
	}
}

func (e *env) revoke(t *testing.T, path string) {
	t.Helper()
	apitest.RequireStatus(t, e.do(t, e.staff, http.MethodDelete, path), http.StatusNoContent)
}

func TestRevokeRecipient_PublishesOnlyToRevokedUser(t *testing.T) {
	e := setup(t, options{})
	a, b := e.newStaff(t), e.newStaff(t)
	res := e.sendToUsers(t, e.staff, a, b)
	path := "/files/" + res.File.ID.String() + "/recipients/" + a.ID.String()
	e.requireCommittedWhenPublished(t, "select count(*) from file_recipients where file_id = $1 and revoked_at is not null", res.File.ID)

	apitest.RequireError(t, e.do(t, b, http.MethodDelete, path), http.StatusForbidden, "forbidden")
	if events := e.revokedEvents(); len(events) != 0 {
		t.Fatalf("rejected revocation sent %d events", len(events))
	}

	e.revoke(t, path)
	e.requireRevokedEvent(t, res.File.ID, a)
	e.revoke(t, path)
	e.requireRevokedEvent(t, res.File.ID, a)
}

func TestRevoke_PublishesToRemainingRecipients(t *testing.T) {
	e := setup(t, options{})
	a, b, c := e.newStaff(t), e.newStaff(t), e.newStaff(t)
	res := e.sendToUsers(t, e.staff, a, b, c)
	path := "/files/" + res.File.ID.String()
	e.revoke(t, path+"/recipients/"+a.ID.String())
	e.publisher.reset()
	e.requireCommittedWhenPublished(t, "select count(*) from files where id = $1 and revoked_at is not null", res.File.ID)

	apitest.RequireError(t, e.do(t, b, http.MethodDelete, path), http.StatusForbidden, "forbidden")
	if events := e.revokedEvents(); len(events) != 0 {
		t.Fatalf("rejected revocation sent %d events", len(events))
	}

	e.revoke(t, path)
	e.requireRevokedEvent(t, res.File.ID, b, c)
	e.revoke(t, path)
	e.requireRevokedEvent(t, res.File.ID, b, c)
}

func TestRevoke_PublishesToChannelMembers(t *testing.T) {
	e := setup(t, options{})
	member, other, revoked := e.newStaff(t), e.newStaff(t), e.newStaff(t)
	e.createChannel(t, e.staff, e.newStaff(t))
	channel := e.createChannel(t, e.staff, member, other, revoked)
	rec := e.upload(t, e.staff, []field{{"conversation_id", channel.String()}, {"client_msg_id", uuid.NewString()}}, "c.txt", []byte("isi"))
	apitest.RequireStatus(t, rec, http.StatusCreated)
	fileID := apitest.Decode[uploadResponse](t, rec).File.ID
	if _, err := e.pool.Exec(t.Context(), "insert into file_recipients (file_id, user_id, revoked_at) values ($1, $2, now())", fileID, revoked.ID); err != nil {
		t.Fatalf("insert revoked recipient: %v", err)
	}

	e.revoke(t, "/files/"+fileID.String())
	e.requireRevokedEvent(t, fileID, member, other)
}

func TestRevoke_TaskFilePublishesNothing(t *testing.T) {
	e := setup(t, options{})
	taskID := e.createTask(t, map[uuid.UUID]string{e.staff.ID: "in_progress"})
	rec := e.upload(t, e.staff, []field{{"task_id", taskID.String()}}, "t.txt", []byte("isi"))
	apitest.RequireStatus(t, rec, http.StatusCreated)

	e.revoke(t, "/files/"+apitest.Decode[uploadResponse](t, rec).File.ID.String())
	if events := e.revokedEvents(); len(events) != 0 {
		t.Fatalf("task file revocation sent %d events", len(events))
	}
}

func TestRevoke_RolledBackPublishesNothing(t *testing.T) {
	e := setup(t, options{})
	a := e.newStaff(t)
	res := e.sendToUsers(t, e.staff, a)
	path := "/files/" + res.File.ID.String()
	e.auditor.fail.Store(true)

	for _, p := range []string{path, path + "/recipients/" + a.ID.String()} {
		apitest.RequireError(t, e.do(t, e.staff, http.MethodDelete, p), http.StatusInternalServerError, "internal_error")
	}
	if events := e.revokedEvents(); len(events) != 0 {
		t.Fatalf("rolled back revocation sent %d events", len(events))
	}
}

func TestRevoke_AudienceFailureKeepsRevocation(t *testing.T) {
	e := setup(t, options{})
	res := e.sendToUsers(t, e.staff, e.newStaff(t))
	e.auditor.onLog = func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "alter table conversation_members rename to conversation_members_moved")
		return err
	}

	e.revoke(t, "/files/"+res.File.ID.String())
	if n := e.count(t, "select count(*) from files where id = $1 and revoked_at is not null", res.File.ID); n != 1 {
		t.Fatal("revocation was not kept")
	}
	if events := e.revokedEvents(); len(events) != 0 {
		t.Fatalf("events = %d, want 0 when the audience cannot be read", len(events))
	}
}

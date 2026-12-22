package file_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"

	"inventaris-kantor.local/internal/file/commitfault"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func (e *env) newRecipientUpload(t *testing.T) *http.Request {
	t.Helper()
	body, contentType := multipartBody(t,
		[]field{{"recipient_ids", e.newStaff(t).ID.String()}, {"client_msg_id", uuid.NewString()}},
		&filePart{name: "a.txt", content: []byte("isi")}, nil)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/files", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Origin", apitest.Origin)
	req.AddCookie(testdb.SessionCookie(t, e.pool, e.staff.ID))
	return req
}

func (e *env) requireUploadSaved(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if n := e.count(t, "select count(*) from files"); n != 1 {
		t.Fatalf("files = %d, want 1", n)
	}
	if deletes := e.storage.deleteKeys(); len(deletes) != 0 {
		t.Fatalf("deleted %v although the database refers to it", deletes)
	}
	apitest.RequireStatus(t, rec, http.StatusCreated)
	res := apitest.Decode[uploadResponse](t, rec)
	if got := e.messenger.announcedIDs(); len(got) != 1 || !slices.Equal(got, res.MessageIDs) {
		t.Fatalf("announced = %v, want %v", got, res.MessageIDs)
	}
	dl := e.do(t, e.staff, http.MethodGet, e.downloadPath(res.File.ID))
	apitest.RequireStatus(t, dl, http.StatusOK)
	if dl.Body.String() != "isi" {
		t.Fatalf("body = %q", dl.Body.String())
	}
}

func TestUpload_CommitReplyLostKeepsReferencedObject(t *testing.T) {
	e := setup(t, options{commitFault: commitfault.ReplyLost})
	e.requireUploadSaved(t, apitest.Serve(t, e.router, e.newRecipientUpload(t)))
}

func TestUpload_ClientDisconnectDuringSaveKeepsUpload(t *testing.T) {
	e := setup(t, options{})
	ctx, disconnect := context.WithCancel(t.Context())
	defer disconnect()
	e.messenger.onPost = disconnect
	e.requireUploadSaved(t, apitest.Serve(t, e.router, e.newRecipientUpload(t).WithContext(ctx)))
}

func TestUpload_CommitNeverSentDeletesObject(t *testing.T) {
	e := setup(t, options{commitFault: commitfault.NeverSent})
	rec := apitest.Serve(t, e.router, e.newRecipientUpload(t))
	apitest.RequireError(t, rec, http.StatusInternalServerError, "internal_error")
	if n := e.count(t, "select count(*) from files"); n != 0 {
		t.Fatalf("files = %d, want 0", n)
	}
	if puts, deletes := e.storage.putKeys(), e.storage.deleteKeys(); len(puts) != 1 || !slices.Equal(puts, deletes) {
		t.Fatalf("puts = %v, deletes = %v; want stored object deleted", puts, deletes)
	}
}

func TestUpload_UnverifiableCommitKeepsObject(t *testing.T) {
	e := setup(t, options{commitFault: commitfault.ReplyLostThenDown})
	rec := apitest.Serve(t, e.router, e.newRecipientUpload(t))
	apitest.RequireError(t, rec, http.StatusInternalServerError, "internal_error")
	if puts, deletes := e.storage.putKeys(), e.storage.deleteKeys(); len(puts) != 1 || len(deletes) != 0 {
		t.Fatalf("puts = %v, deletes = %v; want stored object kept", puts, deletes)
	}
}

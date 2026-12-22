package file_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/google/uuid"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/file"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func TestFILE01_SendToThreeUsersCreatesOneFileAndThreeDMs(t *testing.T) {
	e := setup(t, options{})
	a, b, c := e.newStaff(t), e.head, e.admin
	recipients := []uuid.UUID{a.ID, b.ID, c.ID}

	res := e.sendToUsers(t, e.staff, a, b, c)

	if n := e.count(t, "select count(*) from files"); n != 1 {
		t.Fatalf("files = %d, want 1", n)
	}
	if puts := e.storage.putKeys(); len(puts) != 1 {
		t.Fatalf("storage objects = %d, want 1", len(puts))
	}
	if n := e.count(t, "select count(*) from file_recipients where file_id = $1 and revoked_at is null", res.File.ID); n != 3 {
		t.Fatalf("file_recipients = %d, want 3", n)
	}
	if n := e.count(t, "select count(*) from messages where sender_id = $1", e.staff.ID); n != 3 {
		t.Fatalf("messages = %d, want 3", n)
	}
	if n := e.count(t, `select count(distinct m.conversation_id) from messages m
		join conversations c on c.id = m.conversation_id
		join message_files mf on mf.message_id = m.id
		where c.type = 'dm' and mf.file_id = $1`, res.File.ID); n != 3 {
		t.Fatalf("dm conversations with file = %d, want 3", n)
	}
	for _, r := range recipients {
		if n := e.count(t, `select count(*) from messages m join conversations c on c.id = m.conversation_id
			where c.dm_key = $1 and m.body = 'laporan terlampir'`, dmKeyOf(e.staff.ID, r)); n != 1 {
			t.Fatalf("dm message to %s = %d, want 1", r, n)
		}
	}
	if len(res.MessageIDs) != 3 {
		t.Fatalf("message_ids = %v, want 3", res.MessageIDs)
	}
	if got := e.messenger.announcedIDs(); !slices.Equal(got, res.MessageIDs) {
		t.Fatalf("announced = %v, want %v", got, res.MessageIDs)
	}
	requireEvent(t, e.publisher.all(), recipients, res.File.ID, e.staff.ID)
	requireEvent(t, e.notifier.all(), recipients, res.File.ID, e.staff.ID)
	if n := e.count(t, "select count(*) from notifications where type = $1 and payload->>'file_id' = $2 and user_id = any($3)",
		file.EventFileReceived, res.File.ID.String(), recipients); n != 3 {
		t.Fatalf("notifications = %d, want 3", n)
	}
	if n := e.notifier.nonTxCalls(); n != 0 {
		t.Fatalf("Notify outside transaction called %d times", n)
	}
	if res.File.MimeType == "" || res.File.SizeBytes != int64(len("isi laporan bulanan")) || res.File.OriginalName != "laporan.txt" {
		t.Fatalf("file info = %+v", res.File)
	}
	for _, r := range []contract.Actor{a, b, c} {
		rec := e.do(t, r, http.MethodGet, e.downloadPath(res.File.ID))
		apitest.RequireStatus(t, rec, http.StatusOK)
		if rec.Body.String() != "isi laporan bulanan" {
			t.Fatalf("download body = %q", rec.Body.String())
		}
	}
	e.requireTempDirEmpty(t)
}

func dmKeyOf(a, b uuid.UUID) string {
	x, y := a.String(), b.String()
	if y < x {
		x, y = y, x
	}
	return x + ":" + y
}

func requireEvent(t *testing.T, events []event, recipients []uuid.UUID, fileID, senderID uuid.UUID) {
	t.Helper()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	ev := events[0]
	if ev.kind != file.EventFileReceived {
		t.Fatalf("event kind = %q", ev.kind)
	}
	if !slices.Equal(ev.userIDs, recipients) {
		t.Fatalf("event users = %v, want %v", ev.userIDs, recipients)
	}
	raw := toJSON(t, ev.data)
	for _, want := range []string{`"file_id":"` + fileID.String() + `"`, `"sender_id":"` + senderID.String() + `"`, `"original_name":"laporan.txt"`} {
		if !strings.Contains(raw, want) {
			t.Fatalf("event data %s missing %s", raw, want)
		}
	}
}

func TestUpload_ResendSameClientMsgIDDoesNotDuplicate(t *testing.T) {
	e := setup(t, options{})
	a, b := e.newStaff(t), e.head
	fields := []field{
		{"recipient_ids", a.ID.String() + "," + b.ID.String()},
		{"client_msg_id", uuid.NewString()},
	}
	first := e.upload(t, e.staff, fields, "data.txt", []byte("pertama"))
	apitest.RequireStatus(t, first, http.StatusCreated)
	firstRes := apitest.Decode[uploadResponse](t, first)

	second := e.upload(t, e.staff, fields, "data.txt", []byte("pertama"))
	apitest.RequireStatus(t, second, http.StatusOK)
	secondRes := apitest.Decode[uploadResponse](t, second)

	if secondRes.File.ID != firstRes.File.ID || !slices.Equal(secondRes.MessageIDs, firstRes.MessageIDs) {
		t.Fatalf("resend = %+v, want %+v", secondRes, firstRes)
	}
	if n := e.count(t, "select count(*) from files"); n != 1 {
		t.Fatalf("files = %d, want 1", n)
	}
	if n := e.count(t, "select count(*) from messages"); n != 2 {
		t.Fatalf("messages = %d, want 2", n)
	}
	puts, deletes := e.storage.putKeys(), e.storage.deleteKeys()
	if len(puts) != 2 || !slices.Equal(deletes, puts[1:]) {
		t.Fatalf("puts = %v, deletes = %v; want duplicate object deleted", puts, deletes)
	}
	if _, err := e.storage.Get(t.Context(), puts[1]); !errors.Is(err, file.ErrObjectNotFound) {
		t.Fatalf("duplicate object still stored: %v", err)
	}
	if len(e.publisher.all()) != 1 || len(e.notifier.all()) != 1 {
		t.Fatalf("resend must not emit events again")
	}
}

func TestUpload_ClientMsgIDUsedByPlainMessageRejected(t *testing.T) {
	e := setup(t, options{})
	member := e.newStaff(t)
	channel := e.createChannel(t, e.staff, member)
	clientMsgID := uuid.New()
	if _, err := e.pool.Exec(t.Context(),
		"insert into messages (conversation_id, sender_id, body, client_msg_id) values ($1, $2, 'teks', $3)",
		channel, e.staff.ID, clientMsgID); err != nil {
		t.Fatalf("insert message: %v", err)
	}
	rec := e.upload(t, e.staff, []field{{"conversation_id", channel.String()}, {"client_msg_id", clientMsgID.String()}}, "a.txt", []byte("x"))
	apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
	if n := e.count(t, "select count(*) from files"); n != 0 {
		t.Fatalf("files = %d, want 0", n)
	}
	if puts, deletes := e.storage.putKeys(), e.storage.deleteKeys(); !slices.Equal(puts, deletes) {
		t.Fatalf("puts = %v, deletes = %v; want object cleaned up", puts, deletes)
	}
}

func TestFILE02_NonRecipientCannotDownload(t *testing.T) {
	e := setup(t, options{})
	recipient := e.newStaff(t)
	outsider := e.newStaff(t)
	res := e.sendToUsers(t, e.staff, recipient)

	for _, path := range []string{e.downloadPath(res.File.ID), "/files/" + res.File.ID.String()} {
		rec := e.do(t, outsider, http.MethodGet, path)
		apitest.RequireError(t, rec, http.StatusNotFound, "not_found")
	}
	if n := e.count(t, "select count(*) from file_downloads where user_id = $1", outsider.ID); n != 0 {
		t.Fatalf("outsider download recorded")
	}
	rec := e.do(t, recipient, http.MethodGet, e.downloadPath(res.File.ID))
	apitest.RequireStatus(t, rec, http.StatusOK)
}

func TestDownload_AdminNotParticipantGets404(t *testing.T) {
	e := setup(t, options{})
	recipient := e.newStaff(t)
	res := e.sendToUsers(t, e.staff, recipient)
	channel := e.createChannel(t, e.staff, recipient)
	chRec := e.upload(t, e.staff, []field{{"conversation_id", channel.String()}, {"client_msg_id", uuid.NewString()}}, "c.txt", []byte("channel"))
	apitest.RequireStatus(t, chRec, http.StatusCreated)
	chRes := apitest.Decode[uploadResponse](t, chRec)

	for _, id := range []uuid.UUID{res.File.ID, chRes.File.ID} {
		rec := e.do(t, e.admin, http.MethodGet, e.downloadPath(id))
		apitest.RequireError(t, rec, http.StatusNotFound, "not_found")
		rec = e.do(t, e.admin, http.MethodGet, "/files/"+id.String())
		apitest.RequireError(t, rec, http.StatusNotFound, "not_found")
		rec = e.do(t, e.admin, http.MethodDelete, "/files/"+id.String())
		apitest.RequireError(t, rec, http.StatusNotFound, "not_found")
	}
}

func TestFILE03_RevokedRecipientCannotDownload(t *testing.T) {
	e := setup(t, options{})
	a, b := e.newStaff(t), e.newStaff(t)
	res := e.sendToUsers(t, e.staff, a, b)
	apitest.RequireStatus(t, e.do(t, a, http.MethodGet, e.downloadPath(res.File.ID)), http.StatusOK)

	rec := e.do(t, e.staff, http.MethodDelete, "/files/"+res.File.ID.String()+"/recipients/"+a.ID.String())
	apitest.RequireStatus(t, rec, http.StatusNoContent)

	apitest.RequireError(t, e.do(t, a, http.MethodGet, e.downloadPath(res.File.ID)), http.StatusNotFound, "not_found")
	apitest.RequireError(t, e.do(t, a, http.MethodGet, "/files/"+res.File.ID.String()), http.StatusNotFound, "not_found")
	apitest.RequireStatus(t, e.do(t, b, http.MethodGet, e.downloadPath(res.File.ID)), http.StatusOK)
	if n := e.count(t, "select count(*) from audit_logs where action = $1 and target_id = $2 and actor_id = $3",
		file.ActionFileRecipientRevoked, res.File.ID.String(), e.staff.ID); n != 1 {
		t.Fatalf("recipient revoke audit = %d, want 1", n)
	}
	if puts := e.storage.putKeys(); len(e.storage.deleteKeys()) != 0 || len(puts) != 1 {
		t.Fatalf("revocation must not delete stored object")
	}
}

func TestRevoke_AllRecipientsButOwner(t *testing.T) {
	e := setup(t, options{})
	a := e.newStaff(t)
	member := e.newStaff(t)
	res := e.sendToUsers(t, e.staff, a)
	channel := e.createChannel(t, e.staff, member)
	chRec := e.upload(t, e.staff, []field{{"conversation_id", channel.String()}, {"client_msg_id", uuid.NewString()}}, "c.txt", []byte("channel"))
	apitest.RequireStatus(t, chRec, http.StatusCreated)
	chRes := apitest.Decode[uploadResponse](t, chRec)

	for _, tc := range []struct {
		id     uuid.UUID
		reader contract.Actor
	}{{res.File.ID, a}, {chRes.File.ID, member}} {
		apitest.RequireStatus(t, e.do(t, tc.reader, http.MethodGet, e.downloadPath(tc.id)), http.StatusOK)
		apitest.RequireStatus(t, e.do(t, e.staff, http.MethodDelete, "/files/"+tc.id.String()), http.StatusNoContent)
		apitest.RequireError(t, e.do(t, tc.reader, http.MethodGet, e.downloadPath(tc.id)), http.StatusNotFound, "not_found")
		owner := e.do(t, e.staff, http.MethodGet, e.downloadPath(tc.id))
		apitest.RequireStatus(t, owner, http.StatusOK)
		if n := e.count(t, "select count(*) from audit_logs where action = $1 and target_id = $2", file.ActionFileRevoked, tc.id.String()); n != 1 {
			t.Fatalf("revoke audit = %d, want 1", n)
		}
	}
	apitest.RequireStatus(t, e.do(t, e.staff, http.MethodDelete, "/files/"+res.File.ID.String()), http.StatusNoContent)
	if n := e.count(t, "select count(*) from audit_logs where action = $1 and target_id = $2", file.ActionFileRevoked, res.File.ID.String()); n != 1 {
		t.Fatalf("repeated revoke must not add audit entries, got %d", n)
	}
	if len(e.storage.deleteKeys()) != 0 {
		t.Fatalf("revocation must not delete stored objects")
	}
}

func TestRevoke_NonOwnerCannotRevoke(t *testing.T) {
	e := setup(t, options{})
	a, b := e.newStaff(t), e.newStaff(t)
	outsider := e.newStaff(t)
	res := e.sendToUsers(t, e.staff, a, b)
	fileURL := "/files/" + res.File.ID.String()

	apitest.RequireError(t, e.do(t, a, http.MethodDelete, fileURL), http.StatusForbidden, "forbidden")
	apitest.RequireError(t, e.do(t, a, http.MethodDelete, fileURL+"/recipients/"+b.ID.String()), http.StatusForbidden, "forbidden")
	apitest.RequireError(t, e.do(t, outsider, http.MethodDelete, fileURL), http.StatusNotFound, "not_found")
	apitest.RequireError(t, e.do(t, outsider, http.MethodDelete, fileURL+"/recipients/"+b.ID.String()), http.StatusNotFound, "not_found")
	apitest.RequireError(t, e.do(t, e.staff, http.MethodDelete, fileURL+"/recipients/"+outsider.ID.String()), http.StatusNotFound, "not_found")

	if n := e.count(t, "select count(*) from file_recipients where file_id = $1 and revoked_at is not null", res.File.ID); n != 0 {
		t.Fatalf("revoked recipients = %d, want 0", n)
	}
	if n := e.count(t, "select count(*) from files where revoked_at is not null"); n != 0 {
		t.Fatalf("file revoked by non-owner")
	}
	apitest.RequireStatus(t, e.do(t, b, http.MethodGet, e.downloadPath(res.File.ID)), http.StatusOK)
}

func TestFILE04_FileOverLimitRejectedWith413(t *testing.T) {
	const limit = 1024
	e := setup(t, options{maxUploadBytes: limit})
	recipient := e.newStaff(t)
	fields := []field{{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}}

	rec := e.upload(t, e.staff, fields, "besar.bin", bytes.Repeat([]byte("a"), limit+1))
	apitest.RequireError(t, rec, http.StatusRequestEntityTooLarge, "file_too_large")
	e.requireNothingStored(t)

	rec = e.upload(t, e.staff, fields, "pas.bin", bytes.Repeat([]byte("a"), limit))
	apitest.RequireStatus(t, rec, http.StatusCreated)
	e.requireTempDirEmpty(t)
}

func TestFILE05_EICARRejectedWith422(t *testing.T) {
	e := setup(t, options{})
	recipient := e.newStaff(t)
	rec := e.upload(t, e.staff, []field{{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}}, "dokumen.txt", eicar())
	apitest.RequireError(t, rec, http.StatusUnprocessableEntity, "file_rejected")
	e.requireNothingStored(t)
	if len(e.publisher.all()) != 0 || len(e.notifier.all()) != 0 {
		t.Fatalf("rejected upload must not emit events")
	}
}

func TestFILE06_OwnerSeesWhoDownloaded(t *testing.T) {
	e := setup(t, options{})
	a, b := e.newStaff(t), e.newStaff(t)
	res := e.sendToUsers(t, e.staff, a, b)
	apitest.RequireStatus(t, e.do(t, a, http.MethodGet, e.downloadPath(res.File.ID)), http.StatusOK)
	apitest.RequireStatus(t, e.do(t, e.staff, http.MethodDelete, "/files/"+res.File.ID.String()+"/recipients/"+b.ID.String()), http.StatusNoContent)

	rec := e.do(t, e.staff, http.MethodGet, "/files/"+res.File.ID.String())
	apitest.RequireStatus(t, rec, http.StatusOK)
	info := apitest.Decode[fileInfo](t, rec)
	if info.Downloads == nil || len(*info.Downloads) != 1 {
		t.Fatalf("downloads = %+v, want one entry", info.Downloads)
	}
	d := (*info.Downloads)[0]
	if d.UserID != a.ID || d.DownloadedAt.IsZero() || d.DownloadedAt.Location().String() != "UTC" {
		t.Fatalf("download = %+v, want user %s with UTC time", d, a.ID)
	}
	if info.Recipients == nil || len(*info.Recipients) != 2 {
		t.Fatalf("recipients = %+v, want two", info.Recipients)
	}
	for _, r := range *info.Recipients {
		revoked := r.RevokedAt != nil
		if revoked != (r.UserID == b.ID) {
			t.Fatalf("recipient %s revoked = %v", r.UserID, revoked)
		}
	}
	if !strings.Contains(rec.Body.String(), `"downloaded_at":"`) || !strings.Contains(rec.Body.String(), "Z\"") {
		t.Fatalf("times must be RFC 3339 UTC: %s", rec.Body.String())
	}

	rec = e.do(t, a, http.MethodGet, "/files/"+res.File.ID.String())
	apitest.RequireStatus(t, rec, http.StatusOK)
	if strings.Contains(rec.Body.String(), "downloads") || strings.Contains(rec.Body.String(), "recipients") {
		t.Fatalf("non-owner must not see download status: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "storage") || strings.Contains(rec.Body.String(), e.storage.putKeys()[0]) {
		t.Fatalf("storage key leaked: %s", rec.Body.String())
	}
}

func TestUpload_DestinationMustBeExactlyOne(t *testing.T) {
	e := setup(t, options{})
	recipient := e.newStaff(t)
	channel := e.createChannel(t, e.staff, recipient)
	task := e.createTask(t, map[uuid.UUID]string{e.staff.ID: "in_progress"})
	cases := map[string][]field{
		"empty":             {{"client_msg_id", uuid.NewString()}},
		"users and channel": {{"recipient_ids", recipient.ID.String()}, {"conversation_id", channel.String()}, {"client_msg_id", uuid.NewString()}},
		"channel and task":  {{"conversation_id", channel.String()}, {"task_id", task.String()}, {"client_msg_id", uuid.NewString()}},
		"empty recipients":  {{"recipient_ids", ""}, {"client_msg_id", uuid.NewString()}},
		"no client_msg_id":  {{"recipient_ids", recipient.ID.String()}},
		"channel no msg id": {{"conversation_id", channel.String()}},
		"self":              {{"recipient_ids", e.staff.ID.String()}, {"client_msg_id", uuid.NewString()}},
		"duplicate":         {{"recipient_ids", recipient.ID.String() + "," + recipient.ID.String()}, {"client_msg_id", uuid.NewString()}},
		"unknown user":      {{"recipient_ids", uuid.NewString()}, {"client_msg_id", uuid.NewString()}},
		"unknown field":     {{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}, {"folder", "x"}},
		"body too long":     {{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}, {"body", strings.Repeat("a", 4001)}},
		"body on task":      {{"task_id", task.String()}, {"body", "catatan"}},
	}
	for name, fields := range cases {
		t.Run(name, func(t *testing.T) {
			rec := e.upload(t, e.staff, fields, "a.txt", []byte("isi"))
			apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
		})
	}
	e.requireNothingStored(t)
}

func TestUpload_InactiveRecipientRejected(t *testing.T) {
	e := setup(t, options{})
	inactive := testdb.CreateUserWith(t, e.pool, contract.RoleStaff, &e.division, testdb.UserOptions{Inactive: true})
	rec := e.upload(t, e.staff, []field{{"recipient_ids", inactive.ID.String()}, {"client_msg_id", uuid.NewString()}}, "a.txt", []byte("isi"))
	apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
	e.requireNothingStored(t)
}

func TestUpload_FieldsMustPrecedeFile(t *testing.T) {
	e := setup(t, options{})
	recipient := e.newStaff(t)
	rec := e.uploadParts(t, e.staff,
		[]field{{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}},
		&filePart{name: "a.txt", content: []byte("isi")},
		[]field{{"body", "telat"}})
	apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
	e.requireNothingStored(t)

	rec = e.uploadParts(t, e.staff, []field{{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}}, nil, nil)
	apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
	e.requireNothingStored(t)
}

func TestUpload_PermissionCheckedBeforeFileIsRead(t *testing.T) {
	e := setup(t, options{maxUploadBytes: 1024})
	outsider := e.newStaff(t)
	channel := e.createChannel(t, e.head, outsider)
	rec := e.upload(t, e.staff, []field{{"conversation_id", channel.String()}, {"client_msg_id", uuid.NewString()}}, "besar.bin", bytes.Repeat([]byte("a"), 4096))
	apitest.RequireError(t, rec, http.StatusNotFound, "not_found")
	e.requireNothingStored(t)
}

func TestUpload_ChannelNonMemberRejected(t *testing.T) {
	e := setup(t, options{})
	channel := e.createChannel(t, e.head)
	for _, id := range []uuid.UUID{channel, uuid.New()} {
		rec := e.upload(t, e.staff, []field{{"conversation_id", id.String()}, {"client_msg_id", uuid.NewString()}}, "a.txt", []byte("isi"))
		apitest.RequireError(t, rec, http.StatusNotFound, "not_found")
	}
	e.requireNothingStored(t)
}

func TestUpload_ChannelRejectsDMConversation(t *testing.T) {
	e := setup(t, options{})
	other := e.newStaff(t)
	tx, err := e.pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	dm, err := e.messenger.EnsureDM(t.Context(), tx, e.staff.ID, other.ID)
	if err != nil {
		t.Fatalf("ensure dm: %v", err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit: %v", err)
	}
	rec := e.upload(t, e.staff, []field{{"conversation_id", dm.String()}, {"client_msg_id", uuid.NewString()}}, "a.txt", []byte("isi"))
	apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
	e.requireNothingStored(t)
}

func TestUpload_ChannelMemberCreatesOneMessage(t *testing.T) {
	e := setup(t, options{})
	member, outsider := e.newStaff(t), e.newStaff(t)
	channel := e.createChannel(t, e.staff, member)
	rec := e.upload(t, e.staff, []field{{"conversation_id", channel.String()}, {"client_msg_id", uuid.NewString()}}, "rapat.txt", []byte("notulen"))
	apitest.RequireStatus(t, rec, http.StatusCreated)
	res := apitest.Decode[uploadResponse](t, rec)

	if len(res.MessageIDs) != 1 {
		t.Fatalf("message_ids = %v, want one", res.MessageIDs)
	}
	if n := e.count(t, "select count(*) from messages where conversation_id = $1 and coalesce(body, '') = ''", channel); n != 1 {
		t.Fatalf("channel messages = %d, want 1 with empty body", n)
	}
	if n := e.count(t, "select count(*) from file_recipients"); n != 0 {
		t.Fatalf("channel upload must not create file_recipients")
	}
	if got := e.messenger.announcedIDs(); !slices.Equal(got, res.MessageIDs) {
		t.Fatalf("announced = %v, want %v", got, res.MessageIDs)
	}
	apitest.RequireStatus(t, e.do(t, member, http.MethodGet, e.downloadPath(res.File.ID)), http.StatusOK)
	apitest.RequireError(t, e.do(t, outsider, http.MethodGet, e.downloadPath(res.File.ID)), http.StatusNotFound, "not_found")
}

func TestUpload_TaskAttachmentRules(t *testing.T) {
	e := setup(t, options{})
	done, cancelled, active, otherStaff := e.newStaff(t), e.newStaff(t), e.newStaff(t), e.newStaff(t)
	task := e.createTask(t, map[uuid.UUID]string{
		done.ID:      "done",
		cancelled.ID: "cancelled",
		active.ID:    "in_progress",
	})
	otherDivision := testdb.CreateDivision(t, e.pool, "Keuangan")
	otherHead := testdb.CreateUser(t, e.pool, contract.RoleHead, &otherDivision)
	attach := func(actor contract.Actor) *httptest.ResponseRecorder {
		return e.upload(t, actor, []field{{"task_id", task.String()}}, "lampiran.txt", []byte("lampiran"))
	}

	for name, tc := range map[string]struct {
		actor  contract.Actor
		status int
		code   string
	}{
		"done staff":         {done, http.StatusForbidden, "forbidden"},
		"cancelled staff":    {cancelled, http.StatusForbidden, "forbidden"},
		"not assigned staff": {otherStaff, http.StatusNotFound, "not_found"},
		"other head":         {otherHead, http.StatusNotFound, "not_found"},
	} {
		t.Run(name, func(t *testing.T) {
			apitest.RequireError(t, attach(tc.actor), tc.status, tc.code)
		})
	}
	e.requireNothingStored(t)

	headRec := attach(e.head)
	apitest.RequireStatus(t, headRec, http.StatusCreated)
	staffRec := attach(active)
	apitest.RequireStatus(t, staffRec, http.StatusCreated)
	apitest.RequireStatus(t, attach(e.admin), http.StatusCreated)
	headRes := apitest.Decode[uploadResponse](t, headRec)
	if len(headRes.MessageIDs) != 0 {
		t.Fatalf("task attachment must not create messages: %v", headRes.MessageIDs)
	}
	if n := e.count(t, "select count(*) from task_files where task_id = $1", task); n != 3 {
		t.Fatalf("task_files = %d, want 3", n)
	}
	if n := e.count(t, "select count(*) from messages"); n != 0 {
		t.Fatalf("messages = %d, want 0", n)
	}

	apitest.RequireStatus(t, e.do(t, done, http.MethodGet, e.downloadPath(headRes.File.ID)), http.StatusOK)
	apitest.RequireError(t, e.do(t, otherStaff, http.MethodGet, e.downloadPath(headRes.File.ID)), http.StatusNotFound, "not_found")
	adminDownload := e.do(t, e.admin, http.MethodGet, e.downloadPath(headRes.File.ID))
	apitest.RequireStatus(t, adminDownload, http.StatusOK)
	if got := adminDownload.Body.String(); got != "lampiran" {
		t.Fatalf("admin download body = %q", got)
	}
}

func TestUpload_ScannerUnavailableReturns503(t *testing.T) {
	e := setup(t, options{clamAddr: "127.0.0.1:1"})
	recipient := e.newStaff(t)
	rec := e.upload(t, e.staff, []field{{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}}, "a.txt", []byte("isi"))
	apitest.RequireError(t, rec, http.StatusServiceUnavailable, "scanner_unavailable")
	e.requireNothingStored(t)
}

func TestUpload_FailureMidwayCleansUpStorage(t *testing.T) {
	e := setup(t, options{failPost: true})
	recipient := e.newStaff(t)
	rec := e.upload(t, e.staff, []field{{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}}, "a.txt", []byte("isi"))
	apitest.RequireError(t, rec, http.StatusInternalServerError, "internal_error")

	puts, deletes := e.storage.putKeys(), e.storage.deleteKeys()
	if len(puts) != 1 || !slices.Equal(puts, deletes) {
		t.Fatalf("puts = %v, deletes = %v; want stored object deleted", puts, deletes)
	}
	if _, err := e.storage.Get(context.WithoutCancel(t.Context()), puts[0]); !errors.Is(err, file.ErrObjectNotFound) {
		t.Fatalf("object still stored: %v", err)
	}
	if n := e.count(t, "select count(*) from files"); n != 0 {
		t.Fatalf("files = %d, want 0", n)
	}
	if n := e.count(t, "select count(*) from file_recipients"); n != 0 {
		t.Fatalf("file_recipients = %d, want 0", n)
	}
	e.requireTempDirEmpty(t)
}

func TestUpload_TypeDetectedFromContent(t *testing.T) {
	e := setup(t, options{})
	recipient := e.newStaff(t)
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00")
	rec := e.upload(t, e.staff, []field{{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}}, "bukan-gambar.txt", png)
	apitest.RequireStatus(t, rec, http.StatusCreated)
	res := apitest.Decode[uploadResponse](t, rec)
	if res.File.MimeType != "image/png" {
		t.Fatalf("mime_type = %q, want image/png", res.File.MimeType)
	}
}

func TestDownload_HeadersAndSafeFileName(t *testing.T) {
	e := setup(t, options{})
	recipient := e.newStaff(t)
	name := `Laporan "Q4" ñ;.html`
	rec := e.upload(t, e.staff, []field{{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}}, name, []byte("<script>alert(1)</script>"))
	apitest.RequireStatus(t, rec, http.StatusCreated)
	res := apitest.Decode[uploadResponse](t, rec)

	dl := e.do(t, recipient, http.MethodGet, e.downloadPath(res.File.ID))
	apitest.RequireStatus(t, dl, http.StatusOK)
	h := dl.Header()
	if got := h.Get("Content-Security-Policy"); got != "default-src 'none'; sandbox" {
		t.Fatalf("Content-Security-Policy = %q", got)
	}
	if got := h.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
	want := `attachment; filename="Laporan _Q4_ _;.html"; filename*=UTF-8''Laporan%20%22Q4%22%20%C3%B1%3B.html`
	if got := h.Get("Content-Disposition"); got != want {
		t.Fatalf("Content-Disposition = %q, want %q", got, want)
	}
	if got := h.Get("Content-Type"); got != "application/octet-stream" {
		t.Fatalf("Content-Type = %q", got)
	}
	if dl.Body.String() != "<script>alert(1)</script>" {
		t.Fatalf("body = %q", dl.Body.String())
	}
	if n := e.count(t, "select count(*) from file_downloads where file_id = $1 and user_id = $2", res.File.ID, recipient.ID); n != 1 {
		t.Fatalf("file_downloads = %d, want 1", n)
	}
}

func TestContentDisposition_StripsControlCharacters(t *testing.T) {
	got := file.ContentDisposition("a\r\nb\x00.txt")
	if strings.ContainsAny(got, "\r\n\x00") {
		t.Fatalf("header contains control characters: %q", got)
	}
}

func TestUpload_ChannelAndTaskDoNotNotify(t *testing.T) {
	e := setup(t, options{})
	member := e.newStaff(t)
	channel := e.createChannel(t, e.staff, member)
	task := e.createTask(t, map[uuid.UUID]string{e.staff.ID: "in_progress"})
	apitest.RequireStatus(t, e.upload(t, e.staff, []field{{"conversation_id", channel.String()}, {"client_msg_id", uuid.NewString()}}, "a.txt", []byte("a")), http.StatusCreated)
	apitest.RequireStatus(t, e.upload(t, e.staff, []field{{"task_id", task.String()}}, "b.txt", []byte("b")), http.StatusCreated)
	if len(e.publisher.all()) != 0 || len(e.notifier.all()) != 0 || e.count(t, "select count(*) from notifications") != 0 {
		t.Fatalf("file.received must only go to direct recipients")
	}
}

func TestUpload_NotifyFailureRollsBack(t *testing.T) {
	e := setup(t, options{})
	recipient := e.newStaff(t)
	e.notifier.fail.Store(true)
	rec := e.upload(t, e.staff, []field{{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}}, "a.txt", []byte("isi"))
	apitest.RequireError(t, rec, http.StatusInternalServerError, "internal_error")

	for _, table := range []string{"files", "file_recipients", "messages", "message_files", "conversations", "notifications"} {
		if n := e.count(t, "select count(*) from "+table); n != 0 {
			t.Fatalf("%s = %d, want 0", table, n)
		}
	}
	puts, deletes := e.storage.putKeys(), e.storage.deleteKeys()
	if len(puts) != 1 || !slices.Equal(puts, deletes) {
		t.Fatalf("puts = %v, deletes = %v; want stored object deleted", puts, deletes)
	}
	if _, err := e.storage.Get(t.Context(), puts[0]); !errors.Is(err, file.ErrObjectNotFound) {
		t.Fatalf("object still stored: %v", err)
	}
	if len(e.publisher.all()) != 0 || len(e.messenger.announcedIDs()) != 0 {
		t.Fatalf("failed upload must not emit events")
	}
	e.requireTempDirEmpty(t)
}

func TestRevoke_AuditFailureRollsBack(t *testing.T) {
	e := setup(t, options{})
	a, b := e.newStaff(t), e.newStaff(t)
	res := e.sendToUsers(t, e.staff, a, b)
	fileURL := "/files/" + res.File.ID.String()
	e.auditor.fail.Store(true)

	apitest.RequireError(t, e.do(t, e.staff, http.MethodDelete, fileURL+"/recipients/"+a.ID.String()), http.StatusInternalServerError, "internal_error")
	apitest.RequireError(t, e.do(t, e.staff, http.MethodDelete, fileURL), http.StatusInternalServerError, "internal_error")

	if n := e.count(t, "select count(*) from file_recipients where revoked_at is not null"); n != 0 {
		t.Fatalf("recipient revocation persisted without audit")
	}
	if n := e.count(t, "select count(*) from files where revoked_at is not null"); n != 0 {
		t.Fatalf("file revocation persisted without audit")
	}
	if n := e.count(t, "select count(*) from audit_logs"); n != 0 {
		t.Fatalf("audit_logs = %d, want 0", n)
	}
	for _, r := range []contract.Actor{a, b} {
		apitest.RequireStatus(t, e.do(t, r, http.MethodGet, e.downloadPath(res.File.ID)), http.StatusOK)
	}

	e.auditor.fail.Store(false)
	apitest.RequireStatus(t, e.do(t, e.staff, http.MethodDelete, fileURL+"/recipients/"+a.ID.String()), http.StatusNoContent)
	apitest.RequireError(t, e.do(t, a, http.MethodGet, e.downloadPath(res.File.ID)), http.StatusNotFound, "not_found")
}

func TestUpload_FileNameStripsFormatCharacters(t *testing.T) {
	e := setup(t, options{})
	recipient := e.newStaff(t)
	name := "laporan\u202Egpj.exe\u200B\uFEFF\u2066"
	rec := e.upload(t, e.staff, []field{{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}}, name, []byte("isi"))
	apitest.RequireStatus(t, rec, http.StatusCreated)
	res := apitest.Decode[uploadResponse](t, rec)
	if res.File.OriginalName != "laporangpj.exe" {
		t.Fatalf("original_name = %q, want %q", res.File.OriginalName, "laporangpj.exe")
	}
	for _, r := range res.File.OriginalName {
		if unicode.Is(unicode.Cf, r) {
			t.Fatalf("original_name still contains format character %U", r)
		}
	}
	rec = e.upload(t, e.staff, []field{{"recipient_ids", recipient.ID.String()}, {"client_msg_id", uuid.NewString()}}, "\u202E\u200B", []byte("isi"))
	apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
}

func TestUpload_FinalTaskRejectsAttachments(t *testing.T) {
	e := setup(t, options{maxUploadBytes: 1024})
	done, cancelled := e.newStaff(t), e.newStaff(t)
	task := e.createTask(t, map[uuid.UUID]string{done.ID: "done", cancelled.ID: "cancelled"})
	for _, actor := range []contract.Actor{e.head, done, cancelled} {
		rec := e.upload(t, actor, []field{{"task_id", task.String()}}, "lampiran.txt", []byte("lampiran"))
		apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
	}
	rec := e.upload(t, e.head, []field{{"task_id", task.String()}}, "besar.bin", bytes.Repeat([]byte("a"), 4096))
	apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")
	if n := e.count(t, "select count(*) from task_files"); n != 0 {
		t.Fatalf("task_files = %d, want 0", n)
	}
	e.requireNothingStored(t)
}

func TestUpload_TaskPermissionRecheckedInTransaction(t *testing.T) {
	e := setup(t, options{})
	cases := map[string]struct {
		actor  func(assignee contract.Actor) contract.Actor
		change string
	}{
		"assignee finished during upload": {
			actor:  func(a contract.Actor) contract.Actor { return a },
			change: "update task_assignees set status = 'done' where task_id = $1 and user_id = $2",
		},
		"task became final during upload": {
			actor:  func(contract.Actor) contract.Actor { return e.head },
			change: "update task_assignees set status = 'cancelled' where task_id = $1 and user_id = $2",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assignee := e.newStaff(t)
			task := e.createTask(t, map[uuid.UUID]string{assignee.ID: "in_progress"})
			before := len(e.storage.putKeys())
			e.storage.setBeforePut(func() {
				if _, err := e.pool.Exec(context.WithoutCancel(t.Context()), tc.change, task, assignee.ID); err != nil {
					t.Errorf("change task: %v", err)
				}
			})
			t.Cleanup(func() { e.storage.setBeforePut(nil) })

			rec := e.upload(t, tc.actor(assignee), []field{{"task_id", task.String()}}, "lampiran.txt", []byte("lampiran"))
			apitest.RequireError(t, rec, http.StatusForbidden, "forbidden")

			if n := e.count(t, "select count(*) from task_files where task_id = $1", task); n != 0 {
				t.Fatalf("task_files = %d, want 0", n)
			}
			if n := e.count(t, "select count(*) from files"); n != 0 {
				t.Fatalf("files = %d, want 0", n)
			}
			puts := e.storage.putKeys()[before:]
			if len(puts) != 1 || !slices.Contains(e.storage.deleteKeys(), puts[0]) {
				t.Fatalf("stored object %v not deleted", puts)
			}
			if _, err := e.storage.Get(t.Context(), puts[0]); !errors.Is(err, file.ErrObjectNotFound) {
				t.Fatalf("object still stored: %v", err)
			}
			e.requireTempDirEmpty(t)
		})
	}
}

func TestDownload_CrossSiteRejected(t *testing.T) {
	e := setup(t, options{})
	recipient := e.newStaff(t)
	res := e.sendToUsers(t, e.staff, recipient)
	download := func(site string) *httptest.ResponseRecorder {
		req := apitest.NewRequest(t, http.MethodGet, e.downloadPath(res.File.ID), nil, testdb.SessionCookie(t, e.pool, recipient.ID))
		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}
		return apitest.Serve(t, e.router, req)
	}

	apitest.RequireError(t, download("cross-site"), http.StatusForbidden, "forbidden")
	if n := e.count(t, "select count(*) from file_downloads"); n != 0 {
		t.Fatalf("cross-site download recorded: %d", n)
	}
	for _, site := range []string{"", "same-origin", "same-site", "none"} {
		rec := download(site)
		apitest.RequireStatus(t, rec, http.StatusOK)
	}
	if n := e.count(t, "select count(*) from file_downloads"); n != 4 {
		t.Fatalf("file_downloads = %d, want 4", n)
	}
}

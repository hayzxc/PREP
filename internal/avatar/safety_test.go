package avatar_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/file/commitfault"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

const (
	slowMagic = "SLOWTEST"
	waitLimit = 10 * time.Second
)

type decodeGate struct {
	entered chan struct{}
	release chan struct{}
}

var currentGate atomic.Pointer[decodeGate]

var registerSlowFormat = sync.OnceFunc(func() {
	image.RegisterFormat("slowtest", slowMagic,
		func(io.Reader) (image.Image, error) {
			gate := currentGate.Load()
			gate.entered <- struct{}{}
			<-gate.release
			return image.NewRGBA(image.Rect(0, 0, 8, 8)), nil
		},
		func(io.Reader) (image.Config, error) {
			return image.Config{ColorModel: color.RGBAModel, Width: 8, Height: 8}, nil
		})
})

func waitFor[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(waitLimit):
		t.Fatalf("timed out waiting for %s", what)
		return *new(T)
	}
}

func TestSet_LimitsConcurrentDecodes(t *testing.T) {
	gate := &decodeGate{entered: make(chan struct{}, 4), release: make(chan struct{})}
	currentGate.Store(gate)
	registerSlowFormat()
	e := setup(t)
	releaseAll := sync.OnceFunc(func() { close(gate.release) })
	defer releaseAll()
	set := func(ctx context.Context) <-chan error {
		done := make(chan error, 1)
		go func() {
			_, err := e.svc.Set(ctx, e.staff, []byte(slowMagic))
			done <- err
		}()
		return done
	}

	first, second := set(t.Context()), set(t.Context())
	waitFor(t, gate.entered, "first decode")
	waitFor(t, gate.entered, "second decode")

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cancelled, waiting := set(ctx), set(t.Context())
	select {
	case <-gate.entered:
		t.Fatal("a third photo was decoded while two decodes were running")
	case <-time.After(300 * time.Millisecond):
	}
	cancel()
	if err := waitFor(t, cancelled, "cancelled upload"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled upload err = %v, want context.Canceled", err)
	}

	releaseAll()
	for name, done := range map[string]<-chan error{"first": first, "second": second, "waiting": waiting} {
		if err := waitFor(t, done, name); err != nil {
			t.Fatalf("%s upload: %v", name, err)
		}
	}
	e.requireOnlyObject(t, e.staff)
}

func TestSet_CommitReplyLostKeepsReferencedObject(t *testing.T) {
	e := setupWithFault(t, commitfault.ReplyLost)
	rec := e.upload(t, e.staff, photo(t, 50, 50))
	e.requireOnlyObject(t, e.staff)
	apitest.RequireStatus(t, rec, http.StatusOK)
}

func TestSet_CommitNeverSentDeletesNewObject(t *testing.T) {
	e := setupWithFault(t, commitfault.NeverSent)
	apitest.RequireError(t, e.upload(t, e.staff, photo(t, 50, 50)), http.StatusInternalServerError, "internal_error")
	if id, keys := e.avatarID(t, e.staff), e.storage.keys(); id != nil || len(keys) != 0 {
		t.Fatalf("avatar_id = %v, objects = %v; want none", id, keys)
	}
}

func TestSet_UnverifiableCommitKeepsObject(t *testing.T) {
	e := setupWithFault(t, commitfault.ReplyLostThenDown)
	apitest.RequireError(t, e.upload(t, e.staff, photo(t, 50, 50)), http.StatusInternalServerError, "internal_error")
	e.requireOnlyObject(t, e.staff)
}

func TestRemove_CommitReplyLostDeletesOldObject(t *testing.T) {
	e := setupWithFault(t, commitfault.ReplyLost)
	id := uuid.New()
	if _, err := e.pool.Exec(t.Context(), "update users set avatar_id = $2 where id = $1", e.staff.ID, id); err != nil {
		t.Fatalf("set avatar_id: %v", err)
	}
	if err := e.storage.Put(t.Context(), "avatar-"+id.String(), bytes.NewReader([]byte("lama")), 4, "image/jpeg"); err != nil {
		t.Fatalf("store old photo: %v", err)
	}
	apitest.RequireStatus(t, e.do(t, e.staff, http.MethodDelete, "/me/avatar"), http.StatusNoContent)
	if id, keys := e.avatarID(t, e.staff), e.storage.keys(); id != nil || len(keys) != 0 {
		t.Fatalf("avatar_id = %v, objects = %v; want none", id, keys)
	}
}

func TestSet_ClientDisconnectDuringSaveKeepsPhoto(t *testing.T) {
	e := setup(t)
	ctx, disconnect := context.WithCancel(t.Context())
	defer disconnect()
	e.storage.afterPut = disconnect
	res, err := e.svc.Set(ctx, e.staff, photo(t, 50, 50))
	if err != nil {
		t.Fatalf("set avatar: %v", err)
	}
	if got := e.requireOnlyObject(t, e.staff); res.AvatarID == nil || got != *res.AvatarID {
		t.Fatalf("avatar_id = %s, result = %+v", got, res)
	}
}

func TestSet_ObjectDeletionHasDeadline(t *testing.T) {
	e := setup(t)
	e.uploadOK(t, e.staff, photo(t, 50, 50))
	e.uploadOK(t, e.staff, photo(t, 60, 60))
	e.requireOnlyObject(t, e.staff)
	if e.storage.unboundedDeletes != 0 {
		t.Fatalf("deletes without deadline = %d, want 0", e.storage.unboundedDeletes)
	}
}

func TestSet_StorageFailureKeepsCurrentPhoto(t *testing.T) {
	e := setup(t)
	id := e.uploadOK(t, e.staff, photo(t, 50, 50))
	e.storage.putErr = errors.New("storage down")
	apitest.RequireError(t, e.upload(t, e.staff, colorPhoto(t, 50, 50, blue)), http.StatusInternalServerError, "internal_error")
	if got := e.requireOnlyObject(t, e.staff); got != id {
		t.Fatalf("avatar_id = %s, want unchanged %s", got, id)
	}
}

func (e *env) waitForBlockedSaves(t *testing.T, want int) {
	t.Helper()
	const sql = `select count(distinct a.pid) from pg_stat_activity a join pg_locks l on l.pid = a.pid
		where l.relation = 'users'::regclass and a.wait_event_type = 'Lock'`
	for deadline := time.Now().Add(waitLimit); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if testdb.Count(t, e.pool, sql) == want {
			return
		}
	}
	t.Fatalf("timed out waiting for %d blocked saves", want)
}

func TestSet_ConcurrentUploadsLeaveOneObject(t *testing.T) {
	e := setup(t)
	e.uploadOK(t, e.staff, photo(t, 50, 50))
	photos := [][]byte{colorPhoto(t, 50, 50, red), colorPhoto(t, 50, 50, blue)}
	errs := make(chan error, len(photos))
	err := pgx.BeginFunc(t.Context(), e.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), "select 1 from users where id = $1 for update", e.staff.ID); err != nil {
			return err
		}
		for _, raw := range photos {
			go func() {
				_, err := e.svc.Set(t.Context(), e.staff, raw)
				errs <- err
			}()
		}
		e.waitForBlockedSaves(t, len(photos))
		return nil
	})
	if err != nil {
		t.Fatalf("hold user row: %v", err)
	}
	for range photos {
		if err := waitFor(t, errs, "concurrent upload"); err != nil {
			t.Fatalf("set avatar: %v", err)
		}
	}
	e.requireOnlyObject(t, e.staff)
}

func jpegWithMetadata(t *testing.T, payload string) []byte {
	t.Helper()
	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, image.NewRGBA(image.Rect(0, 0, 40, 40)), nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	body := append([]byte("Exif\x00\x00"), payload...)
	size := len(body) + 2
	segment := append([]byte{0xFF, 0xE1, byte(size >> 8 & 0xFF), byte(size & 0xFF)}, body...)
	return bytes.Join([][]byte{plain.Bytes()[:2], segment, plain.Bytes()[2:]}, nil)
}

func TestSet_StripsPhotoMetadata(t *testing.T) {
	e := setup(t)
	const location = "GPSLatitude=-6.2088"
	raw := jpegWithMetadata(t, location)
	if _, err := jpeg.Decode(bytes.NewReader(raw)); err != nil {
		t.Fatalf("test photo is invalid: %v", err)
	}
	e.uploadOK(t, e.staff, raw)
	rec := e.do(t, e.other, http.MethodGet, avatarPath(e.staff))
	apitest.RequireStatus(t, rec, http.StatusOK)
	for _, marker := range []string{"Exif", location} {
		if !bytes.Contains(raw, []byte(marker)) {
			t.Fatalf("test photo has no %q", marker)
		}
		if bytes.Contains(rec.Body.Bytes(), []byte(marker)) {
			t.Fatalf("served photo still contains %q", marker)
		}
	}
}

func (e *env) showIfNoneMatch(t *testing.T, actor contract.Actor, value string) *httptest.ResponseRecorder {
	t.Helper()
	req := apitest.NewRequest(t, http.MethodGet, avatarPath(e.staff), nil, testdb.SessionCookie(t, e.pool, actor.ID))
	req.Header.Set("If-None-Match", value)
	return apitest.Serve(t, e.router, req)
}

func TestShow_RevalidatesWithETag(t *testing.T) {
	e := setup(t)
	etag := `"` + e.uploadOK(t, e.staff, photo(t, 50, 50)).String() + `"`
	requireHeaders := func(rec *httptest.ResponseRecorder, etag string) {
		t.Helper()
		if got := rec.Header().Get("Cache-Control"); got != "private, no-cache" {
			t.Fatalf("Cache-Control = %q", got)
		}
		if got := rec.Header().Get("ETag"); got != etag {
			t.Fatalf("ETag = %q, want %q", got, etag)
		}
	}
	rec := e.do(t, e.other, http.MethodGet, avatarPath(e.staff))
	apitest.RequireStatus(t, rec, http.StatusOK)
	requireHeaders(rec, etag)

	reads := e.storage.getCount()
	for _, value := range []string{etag, "W/" + etag, `"lain", ` + etag, "*"} {
		rec := e.showIfNoneMatch(t, e.other, value)
		apitest.RequireStatus(t, rec, http.StatusNotModified)
		requireHeaders(rec, etag)
		if rec.Body.Len() != 0 {
			t.Fatalf("304 body has %d bytes", rec.Body.Len())
		}
	}
	if got := e.storage.getCount(); got != reads {
		t.Fatalf("storage reads = %d, want %d", got, reads)
	}

	next := `"` + e.uploadOK(t, e.staff, colorPhoto(t, 50, 50, blue)).String() + `"`
	rec = e.showIfNoneMatch(t, e.other, etag)
	apitest.RequireStatus(t, rec, http.StatusOK)
	requireHeaders(rec, next)

	apitest.RequireStatus(t, e.do(t, e.staff, http.MethodDelete, "/me/avatar"), http.StatusNoContent)
	apitest.RequireError(t, e.showIfNoneMatch(t, e.other, next), http.StatusNotFound, "not_found")
}

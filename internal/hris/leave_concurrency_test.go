package hris_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

func TestHRIS09_ConcurrentLeavesCannotExceedQuota(t *testing.T) {
	e := setupLeave(t)
	periods := [][2]string{{"2027-04-01", "2027-04-07"}, {"2027-05-01", "2027-05-07"}}
	requests := make([]*http.Request, len(periods))
	for i, p := range periods {
		requests[i] = apitest.NewRequest(t, http.MethodPost, "/hris/leaves", leaveBody("annual", p[0], p[1], &e.headOps.ID), testdb.SessionCookie(t, e.pool, e.staffOps.ID))
	}
	tx, pid := e.begin(t)
	if _, err := tx.Exec(t.Context(), "lock table leave_requests in share row exclusive mode"); err != nil {
		t.Fatalf("hold leave requests: %v", err)
	}
	codes := make([]int, len(requests))
	var wg sync.WaitGroup
	for i := range requests {
		wg.Go(func() {
			rec := httptest.NewRecorder()
			e.router.ServeHTTP(rec, requests[i])
			codes[i] = rec.Code
		})
	}
	deadline := time.Now().Add(10 * time.Second)
	for testdb.Count(t, e.pool, blockedSessions, pid) < len(requests) {
		if time.Now().After(deadline) {
			t.Fatal("submissions never overlapped")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit: %v", err)
	}
	wg.Wait()
	slices.Sort(codes)
	if n := testdb.Count(t, e.pool, "select count(*) from leave_requests"); n != 1 || !slices.Equal(codes, []int{http.StatusCreated, http.StatusBadRequest}) {
		t.Fatalf("codes = %v, rows = %d; want one success", codes, n)
	}
}

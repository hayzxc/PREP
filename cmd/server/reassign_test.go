package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"inventaris-kantor.local/internal/contract"
	"inventaris-kantor.local/internal/platform/apitest"
	"inventaris-kantor.local/internal/platform/testdb"
)

const reassignNote = "Penyetuju dialihkan ke kepala divisi atau admin."

type leaveView struct {
	ID                 uuid.UUID       `json:"id"`
	ApprovalID         uuid.UUID       `json:"approval_id"`
	ApproverID         *uuid.UUID      `json:"approver_id"`
	ApproverDivisionID json.RawMessage `json:"approver_division_id"`
	Status             string          `json:"status"`
}

type approvalView struct {
	ID                 uuid.UUID       `json:"id"`
	ApproverID         *uuid.UUID      `json:"approver_id"`
	ApproverDivisionID json.RawMessage `json:"approver_division_id"`
	Status             string          `json:"status"`
	History            []struct {
		ActorID    uuid.UUID `json:"actor_id"`
		FromStatus *string   `json:"from_status"`
		ToStatus   string    `json:"to_status"`
		Note       *string   `json:"note"`
	} `json:"history"`
}

type office struct {
	app
	ops, fin                            uuid.UUID
	admin, hr, head, peer, other, staff contract.Actor
}

func newOffice(t *testing.T) office {
	t.Helper()
	o := office{app: newApp(t)}
	pool := o.db.Pool
	o.ops = testdb.CreateDivision(t, pool, "Operasional")
	o.fin = testdb.CreateDivision(t, pool, "Keuangan")
	o.admin = testdb.CreateUser(t, pool, contract.RoleAdmin, nil)
	o.hr = testdb.CreateUser(t, pool, contract.RoleHR, &o.ops)
	o.head = testdb.CreateUser(t, pool, contract.RoleHead, &o.ops)
	o.peer = testdb.CreateUser(t, pool, contract.RoleHead, &o.ops)
	o.other = testdb.CreateUser(t, pool, contract.RoleHead, &o.fin)
	o.staff = testdb.CreateUser(t, pool, contract.RoleStaff, &o.ops)
	return o
}

func (o office) request(t *testing.T, actor contract.Actor, method, path string, body any) *http.Request {
	t.Helper()
	return apitest.NewRequest(t, method, "/api/v1"+path, body, testdb.SessionCookie(t, o.db.Pool, actor.ID))
}

func (o office) do(t *testing.T, actor contract.Actor, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Serve(t, o.router, o.request(t, actor, method, path, body))
}

func (o office) leave(t *testing.T, requester contract.Actor, approver *uuid.UUID) leaveView {
	t.Helper()
	day := time.Now().AddDate(0, 0, 7).Format(time.DateOnly)
	rec := o.do(t, requester, http.MethodPost, "/hris/leaves", map[string]any{
		"leave_type": "sick", "start_date": day, "end_date": day, "reason": "Kontrol dokter", "approver_id": approver,
	})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	return apitest.Decode[leaveView](t, rec)
}

func decision(id uuid.UUID) (string, map[string]any) {
	return "/approvals/" + id.String() + "/decision", map[string]any{"status": "approved"}
}

func (o office) decide(t *testing.T, actor contract.Actor, id uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	path, body := decision(id)
	return o.do(t, actor, http.MethodPost, path, body)
}

func (o office) requireHidden(t *testing.T, id uuid.UUID, actors ...contract.Actor) {
	t.Helper()
	for _, actor := range actors {
		apitest.RequireError(t, o.do(t, actor, http.MethodGet, "/approvals/"+id.String(), nil), http.StatusNotFound, "not_found")
		apitest.RequireError(t, o.decide(t, actor, id), http.StatusNotFound, "not_found")
		if slices.Contains(o.inbox(t, actor), id) {
			t.Fatalf("%s %s still has the approval in the inbox", actor.Role, actor.ID)
		}
	}
}

func (o office) inbox(t *testing.T, actor contract.Actor) []uuid.UUID {
	t.Helper()
	rec := o.do(t, actor, http.MethodGet, "/approvals?scope=inbox", nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	var ids []uuid.UUID
	for _, item := range apitest.Decode[struct{ Items []approvalView }](t, rec).Items {
		ids = append(ids, item.ID)
	}
	return ids
}

func (o office) approval(t *testing.T, actor contract.Actor, id uuid.UUID) approvalView {
	t.Helper()
	rec := o.do(t, actor, http.MethodGet, "/approvals/"+id.String(), nil)
	apitest.RequireStatus(t, rec, http.StatusOK)
	return apitest.Decode[approvalView](t, rec)
}

func (o office) notifications(t *testing.T, userID uuid.UUID, kind string) int {
	t.Helper()
	return testdb.Count(t, o.db.Pool, "select count(*) from notifications where user_id = $1 and type = $2", userID, kind)
}

func (o office) patchUser(t *testing.T, userID uuid.UUID, body map[string]any) {
	t.Helper()
	apitest.RequireStatus(t, o.do(t, o.admin, http.MethodPatch, "/users/"+userID.String(), body), http.StatusOK)
}

type accountPath struct {
	name, prefix string
	actor        func(office) contract.Actor
}

var movePaths = []accountPath{
	{"users", "/users/", func(o office) contract.Actor { return o.admin }},
	{"hris employees", "/hris/employees/", func(o office) contract.Actor { return o.hr }},
}

func TestAPPR11_HRIS12_MovedHeadLosesPendingLeave(t *testing.T) {
	for _, path := range movePaths {
		t.Run(path.name, func(t *testing.T) {
			o := newOffice(t)
			leave := o.leave(t, o.staff, &o.head.ID)
			if got, want := string(leave.ApproverDivisionID), `"`+o.ops.String()+`"`; got != want {
				t.Fatalf("approver_division_id = %s, want %s", got, want)
			}
			o.requireHidden(t, leave.ApprovalID, o.peer, o.admin)

			mover := path.actor(o)
			apitest.RequireStatus(t, o.do(t, mover, http.MethodPatch, path.prefix+o.head.ID.String(), map[string]any{"division_id": o.fin}), http.StatusOK)

			o.requireHidden(t, leave.ApprovalID, o.head, o.other, o.hr)
			apitest.RequireStatus(t, o.do(t, o.staff, http.MethodGet, "/approvals/"+leave.ApprovalID.String(), nil), http.StatusOK)
			for _, decider := range []contract.Actor{o.peer, o.admin} {
				if !slices.Contains(o.inbox(t, decider), leave.ApprovalID) {
					t.Fatalf("%s does not see the approval in the inbox", decider.Role)
				}
				if n := o.notifications(t, decider.ID, "approval.requested"); n != 1 {
					t.Fatalf("%s notifications = %d, want 1", decider.Role, n)
				}
			}
			if n := o.notifications(t, o.staff.ID, "approval.updated"); n != 0 {
				t.Fatalf("requester notifications = %d, want 0", n)
			}

			detail := o.approval(t, o.peer, leave.ApprovalID)
			if detail.ApproverID != nil || detail.Status != "pending" || len(detail.History) != 2 {
				t.Fatalf("approval = %+v", detail)
			}
			last := detail.History[1]
			if last.ActorID != mover.ID || last.FromStatus == nil || *last.FromStatus != "pending" || last.ToStatus != "pending" || last.Note == nil || *last.Note != reassignNote {
				t.Fatalf("history = %+v", last)
			}
			apitest.RequireStatus(t, o.decide(t, o.peer, leave.ApprovalID), http.StatusOK)
			if n := testdb.Count(t, o.db.Pool, "select count(*) from leave_requests where id = $1 and status = 'approved' and reviewed_by = $2", leave.ID, o.peer.ID); n != 1 {
				t.Fatal("leave was not approved by the new head")
			}
		})
	}
}

func TestAPPR11_AdminDecidesReassignedLeave(t *testing.T) {
	o := newOffice(t)
	leave := o.leave(t, o.hr, &o.head.ID)
	o.patchUser(t, o.head.ID, map[string]any{"division_id": o.fin})
	apitest.RequireStatus(t, o.decide(t, o.admin, leave.ApprovalID), http.StatusOK)
}

func TestAPPR11_HeadAppointedLaterDecides(t *testing.T) {
	o := newOffice(t)
	o.patchUser(t, o.peer.ID, map[string]any{"role": "staff"})
	leave := o.leave(t, o.staff, &o.head.ID)
	o.patchUser(t, o.head.ID, map[string]any{"division_id": o.fin})
	o.requireHidden(t, leave.ApprovalID, o.peer)

	o.patchUser(t, o.peer.ID, map[string]any{"role": "head"})
	if !slices.Contains(o.inbox(t, o.peer), leave.ApprovalID) {
		t.Fatal("new head does not see the approval in the inbox")
	}
	apitest.RequireStatus(t, o.decide(t, o.peer, leave.ApprovalID), http.StatusOK)
}

func TestAPPR11_RequesterPromotedToHeadCannotDecideOwnLeave(t *testing.T) {
	o := newOffice(t)
	leave := o.leave(t, o.staff, &o.head.ID)
	o.patchUser(t, o.staff.ID, map[string]any{"role": "head"})
	o.patchUser(t, o.head.ID, map[string]any{"division_id": o.fin})

	apitest.RequireError(t, o.decide(t, o.staff, leave.ApprovalID), http.StatusForbidden, "forbidden")
	if slices.Contains(o.inbox(t, o.staff), leave.ApprovalID) {
		t.Fatal("requester has the own approval in the inbox")
	}
	if n := o.notifications(t, o.staff.ID, "approval.requested"); n != 0 {
		t.Fatalf("requester notifications = %d, want 0", n)
	}
	apitest.RequireStatus(t, o.decide(t, o.peer, leave.ApprovalID), http.StatusOK)
}

func TestAPPR11_DemotedOrDeactivatedApproverIsReplaced(t *testing.T) {
	for name, change := range map[string]map[string]any{
		"demoted":     {"role": "staff"},
		"became hr":   {"role": "hr"},
		"deactivated": {"is_active": false},
	} {
		t.Run(name, func(t *testing.T) {
			o := newOffice(t)
			leave := o.leave(t, o.staff, &o.head.ID)
			o.patchUser(t, o.head.ID, change)
			if _, ok := change["role"]; ok {
				o.requireHidden(t, leave.ApprovalID, o.head)
			}
			apitest.RequireStatus(t, o.decide(t, o.peer, leave.ApprovalID), http.StatusOK)
		})
	}
	t.Run("deactivated admin", func(t *testing.T) {
		o := newOffice(t)
		second := testdb.CreateUser(t, o.db.Pool, contract.RoleAdmin, nil)
		leave := o.leave(t, o.staff, &second.ID)
		o.requireHidden(t, leave.ApprovalID, o.admin, o.head)
		o.patchUser(t, second.ID, map[string]any{"is_active": false})
		apitest.RequireStatus(t, o.decide(t, o.head, leave.ApprovalID), http.StatusOK)
	})
}

func TestAPPR11_StillEligibleApproverKeepsLeave(t *testing.T) {
	o := newOffice(t)
	leave := o.leave(t, o.staff, &o.head.ID)
	o.patchUser(t, o.head.ID, map[string]any{"name": "Nama Baru"})
	o.patchUser(t, o.head.ID, map[string]any{"role": "admin", "division_id": nil})
	o.requireHidden(t, leave.ApprovalID, o.peer, o.admin)
	if detail := o.approval(t, o.head, leave.ApprovalID); detail.ApproverID == nil || *detail.ApproverID != o.head.ID || len(detail.History) != 1 {
		t.Fatalf("approval = %+v", detail)
	}
	apitest.RequireStatus(t, o.decide(t, o.head, leave.ApprovalID), http.StatusOK)
}

func TestAPPR11_GeneralAndHeadApprovalsAreNotReassigned(t *testing.T) {
	o := newOffice(t)
	rec := o.do(t, o.staff, http.MethodPost, "/approvals", map[string]any{"title": "Laptop", "approver_id": o.head.ID})
	apitest.RequireStatus(t, rec, http.StatusCreated)
	general := apitest.Decode[approvalView](t, rec)
	headLeave := o.leave(t, o.head, nil)
	for name, raw := range map[string]json.RawMessage{"general": general.ApproverDivisionID, "head leave": headLeave.ApproverDivisionID} {
		if string(raw) != "null" {
			t.Fatalf("%s: approver_division_id = %q, want null", name, raw)
		}
	}
	o.requireHidden(t, headLeave.ApprovalID, o.peer)

	o.patchUser(t, o.head.ID, map[string]any{"division_id": o.fin})
	o.requireHidden(t, general.ID, o.peer, o.admin)
	if detail := o.approval(t, o.head, general.ID); detail.ApproverID == nil || len(detail.History) != 1 {
		t.Fatalf("approval = %+v", detail)
	}
	apitest.RequireStatus(t, o.decide(t, o.head, general.ID), http.StatusOK)
}

func TestAPPR11_FinalApprovalsStayUnchanged(t *testing.T) {
	o := newOffice(t)
	decided := o.leave(t, o.staff, &o.head.ID)
	apitest.RequireStatus(t, o.decide(t, o.head, decided.ApprovalID), http.StatusOK)
	cancelled := o.leave(t, o.hr, &o.head.ID)
	apitest.RequireStatus(t, o.do(t, o.hr, http.MethodPost, "/approvals/"+cancelled.ApprovalID.String()+"/cancel", nil), http.StatusOK)

	o.patchUser(t, o.head.ID, map[string]any{"division_id": o.fin})
	if n := testdb.Count(t, o.db.Pool, "select count(*) from approvals where approver_id = $1 and status in ('approved', 'cancelled')", o.head.ID); n != 2 {
		t.Fatalf("final approvals with their approver = %d, want 2", n)
	}
	if n := testdb.Count(t, o.db.Pool, "select count(*) from approval_history"); n != 4 {
		t.Fatalf("history entries = %d, want 4", n)
	}
	o.approval(t, o.head, decided.ApprovalID)
}

func TestAPPR11_HRIS12_FailedReassignmentUndoesAccountChange(t *testing.T) {
	for _, path := range movePaths {
		t.Run(path.name, func(t *testing.T) {
			o := newOffice(t)
			o.leave(t, o.staff, &o.head.ID)
			if _, err := o.db.Pool.Exec(t.Context(), "alter table approval_history add check (from_status is distinct from to_status)"); err != nil {
				t.Fatalf("block reassignment: %v", err)
			}
			rec := o.do(t, path.actor(o), http.MethodPatch, path.prefix+o.head.ID.String(), map[string]any{"division_id": o.fin})
			apitest.RequireError(t, rec, http.StatusInternalServerError, "internal_error")
			const unchanged = "select count(*) from users u join approvals a on a.approver_id = u.id where u.id = $1 and u.division_id = $2"
			if n := testdb.Count(t, o.db.Pool, unchanged, o.head.ID, o.ops); n != 1 {
				t.Fatal("account or approval changed although the reassignment failed")
			}
			if n := testdb.Count(t, o.db.Pool, "select count(*) from employee_mutations"); n != 0 {
				t.Fatalf("mutations = %d, want 0", n)
			}
		})
	}
}

func TestAPPR11_HRIS12_ReassignmentEvents(t *testing.T) {
	for _, path := range movePaths {
		t.Run(path.name, func(t *testing.T) {
			o := newOffice(t)
			srv := httptest.NewServer(o.router)
			t.Cleanup(srv.Close)
			leave := o.leave(t, o.staff, &o.head.ID)
			cookie := func(a contract.Actor) *http.Cookie { return testdb.SessionCookie(t, o.db.Pool, a.ID) }
			peer, admin := dialWS(t, srv, cookie(o.peer)), dialWS(t, srv, cookie(o.admin))
			staff, head := dialWS(t, srv, cookie(o.staff)), dialWS(t, srv, cookie(o.head))

			mover := path.actor(o)
			apitest.RequireStatus(t, o.do(t, mover, http.MethodPatch, path.prefix+o.head.ID.String(), map[string]any{"division_id": o.fin}), http.StatusOK)
			type event struct {
				ApprovalID  uuid.UUID `json:"approval_id"`
				RequesterID uuid.UUID `json:"requester_id"`
				ActorID     uuid.UUID `json:"actor_id"`
				Status      string    `json:"status"`
			}
			decode := func(raw json.RawMessage) event {
				var ev event
				if err := json.Unmarshal(raw, &ev); err != nil {
					t.Fatalf("decode event: %v", err)
				}
				return ev
			}
			requested := event{ApprovalID: leave.ApprovalID, RequesterID: o.staff.ID}
			updated := event{ApprovalID: leave.ApprovalID, RequesterID: o.staff.ID, ActorID: mover.ID, Status: "pending"}
			if got := decode(waitEvent(t, peer, "approval.requested").Data); got != requested {
				t.Fatalf("head event = %+v", got)
			}
			if got := decode(waitEvent(t, admin, "approval.requested").Data); got != requested {
				t.Fatalf("admin event = %+v", got)
			}
			if got := decode(waitEvent(t, staff, "approval.updated").Data); got != updated {
				t.Fatalf("requester event = %+v", got)
			}
			if got := decode(waitEvent(t, head, "approval.updated").Data); got != updated {
				t.Fatalf("former approver event = %+v", got)
			}
		})
	}
}

const blockedSessions = `
with recursive waiting(pid) as (
	select $1::int
	union
	select a.pid from pg_stat_activity a join waiting w on w.pid = any(pg_blocking_pids(a.pid))
)
select count(*) - 1 from waiting`

type pending struct {
	rec  *httptest.ResponseRecorder
	done chan struct{}
}

func (o office) start(req *http.Request) pending {
	p := pending{rec: httptest.NewRecorder(), done: make(chan struct{})}
	go func() {
		defer close(p.done)
		o.router.ServeHTTP(p.rec, req)
	}()
	return p
}

func (p pending) wait(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	select {
	case <-p.done:
	case <-time.After(10 * time.Second):
		t.Fatal("request did not finish")
	}
	return p.rec
}

func (o office) hold(t *testing.T, sql string, args ...any) pgx.Tx {
	t.Helper()
	tx, err := o.db.Pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(context.WithoutCancel(t.Context())); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Errorf("rollback: %v", err)
		}
	})
	if _, err := tx.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return tx
}

func (o office) waitBlocked(t *testing.T, tx pgx.Tx, sessions int) {
	t.Helper()
	pid := int64(tx.Conn().PgConn().PID())
	deadline := time.Now().Add(5 * time.Second)
	for testdb.Count(t, o.db.Pool, blockedSessions, pid) < sessions {
		if time.Now().After(deadline) {
			t.Fatalf("fewer than %d sessions waited for the lock", sessions)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func release(t *testing.T, tx pgx.Tx) {
	t.Helper()
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit: %v", err)
	}
}

func TestAPPR11_HRIS12_ClosingBeforeMoveWins(t *testing.T) {
	for _, path := range movePaths {
		for _, action := range []string{"decision", "cancel"} {
			t.Run(path.name+" "+action, func(t *testing.T) {
				o := newOffice(t)
				leave := o.leave(t, o.staff, &o.head.ID)
				actor, status := o.staff, "cancelled"
				if action == "decision" {
					actor, status = o.head, "approved"
				}
				closing := o.request(t, actor, http.MethodPost, "/approvals/"+leave.ApprovalID.String()+"/"+action, map[string]any{"status": "approved"})
				move := o.request(t, path.actor(o), http.MethodPatch, path.prefix+o.head.ID.String(), map[string]any{"division_id": o.fin})

				tx := o.hold(t, "select 1 from leave_requests where id = $1 for update", leave.ID)
				first := o.start(closing)
				o.waitBlocked(t, tx, 1)
				second := o.start(move)
				o.waitBlocked(t, tx, 2)
				release(t, tx)

				apitest.RequireStatus(t, first.wait(t), http.StatusOK)
				apitest.RequireStatus(t, second.wait(t), http.StatusOK)
				const closed = "select count(*) from approvals where id = $1 and status = $2 and approver_id = $3"
				if n := testdb.Count(t, o.db.Pool, closed, leave.ApprovalID, status, o.head.ID); n != 1 {
					t.Fatalf("approval is not %s with its approver", status)
				}
			})
		}
	}
}

func TestAPPR11_HRIS12_MoveBeforeClosingAppliesNewRule(t *testing.T) {
	for _, path := range movePaths {
		for name, tc := range map[string]struct {
			actor  func(office) contract.Actor
			action string
			status int
		}{
			"former head": {func(o office) contract.Actor { return o.head }, "decision", http.StatusNotFound},
			"new head":    {func(o office) contract.Actor { return o.peer }, "decision", http.StatusOK},
			"admin":       {func(o office) contract.Actor { return o.admin }, "decision", http.StatusOK},
			"requester":   {func(o office) contract.Actor { return o.staff }, "cancel", http.StatusOK},
		} {
			t.Run(path.name+" "+name, func(t *testing.T) {
				o := newOffice(t)
				leave := o.leave(t, o.staff, &o.head.ID)
				closing := o.request(t, tc.actor(o), http.MethodPost, "/approvals/"+leave.ApprovalID.String()+"/"+tc.action, map[string]any{"status": "approved"})
				move := o.request(t, path.actor(o), http.MethodPatch, path.prefix+o.head.ID.String(), map[string]any{"division_id": o.fin})

				tx := o.hold(t, "select 1 from approvals where id = $1 for update", leave.ApprovalID)
				first := o.start(move)
				o.waitBlocked(t, tx, 1)
				second := o.start(closing)
				o.waitBlocked(t, tx, 2)
				release(t, tx)

				apitest.RequireStatus(t, first.wait(t), http.StatusOK)
				apitest.RequireStatus(t, second.wait(t), tc.status)
			})
		}
	}
}

func TestAPPR11_HRIS12_HeadsMovedTogetherDoNotDeadlock(t *testing.T) {
	o := newOffice(t)
	first, second := o.leave(t, o.staff, &o.head.ID), o.leave(t, o.hr, &o.peer.ID)
	byAdmin := o.request(t, o.admin, http.MethodPatch, "/users/"+o.head.ID.String(), map[string]any{"division_id": o.fin})
	byHR := o.request(t, o.hr, http.MethodPatch, "/hris/employees/"+o.peer.ID.String(), map[string]any{"division_id": o.fin})

	tx := o.hold(t, "select 1 from approvals where id in ($1, $2) for update", first.ApprovalID, second.ApprovalID)
	a, b := o.start(byAdmin), o.start(byHR)
	o.waitBlocked(t, tx, 2)
	release(t, tx)
	apitest.RequireStatus(t, a.wait(t), http.StatusOK)
	apitest.RequireStatus(t, b.wait(t), http.StatusOK)

	for _, id := range []uuid.UUID{first.ApprovalID, second.ApprovalID} {
		o.requireHidden(t, id, o.head, o.peer)
		apitest.RequireStatus(t, o.decide(t, o.admin, id), http.StatusOK)
	}
}

func TestHRIS12_LeaveSubmittedDuringMoveIsRejected(t *testing.T) {
	o := newOffice(t)
	day := time.Now().Format(time.DateOnly)
	submit := o.request(t, o.staff, http.MethodPost, "/hris/leaves", map[string]any{
		"leave_type": "sick", "start_date": day, "end_date": day, "reason": "Demam", "approver_id": o.head.ID,
	})
	move := o.request(t, o.hr, http.MethodPatch, "/hris/employees/"+o.head.ID.String(), map[string]any{"division_id": o.fin})
	pendingLeave := o.leave(t, o.hr, &o.head.ID)

	tx := o.hold(t, "select 1 from approvals where id = $1 for update", pendingLeave.ApprovalID)
	first := o.start(move)
	o.waitBlocked(t, tx, 1)
	second := o.start(submit)
	o.waitBlocked(t, tx, 2)
	release(t, tx)
	apitest.RequireStatus(t, first.wait(t), http.StatusOK)
	rec := second.wait(t)
	apitest.RequireError(t, rec, http.StatusBadRequest, "validation_error")
	if !strings.Contains(rec.Body.String(), "kepala divisi Anda") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

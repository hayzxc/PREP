-- name: InsertApproval :one
insert into approvals (id, requester_id, approver_id, subject_type, subject_id, title, description)
values ($1, $2, $3, $4, $5, $6, $7)
on conflict (subject_type, subject_id) where status = 'pending' do nothing
returning *;

-- name: InsertHistory :exec
insert into approval_history (approval_id, actor_id, from_status, to_status, note)
values ($1, $2, $3, $4, $5);

-- name: GetApproval :one
select *
from approvals
where id = $1;

-- name: GetApprovalForUpdate :one
select *
from approvals
where id = $1
for update;

-- name: SetDecision :one
update approvals
set status = sqlc.arg(status), decided_by = sqlc.arg(decided_by), decided_at = now()
where id = sqlc.arg(id)
returning *;

-- name: SetCancelled :one
update approvals
set status = 'cancelled'
where id = $1
returning *;

-- name: ListHistory :many
select h.id, h.actor_id, u.name as actor_name, h.from_status, h.to_status, h.note, h.created_at
from approval_history h
join users u on u.id = h.actor_id
where h.approval_id = $1
order by h.id;

-- name: LockApproverCandidate :one
select role, is_active, division_id
from users
where id = $1
for share;

-- name: LockDecisionUsers :many
select u.id, u.role, u.division_id, u.is_active
from users u
where u.id = sqlc.arg(actor_id)
  or u.id = (select a.requester_id from approvals a where a.id = sqlc.arg(approval_id))
  or (u.role = 'admin' and u.is_active)
order by (u.role = 'admin' and u.is_active) desc, u.id
for share of u;

-- name: ListActiveAdminIDs :many
select id
from users
where role = 'admin' and is_active
order by id;

-- name: ListRequested :many
select *
from approvals a
where a.requester_id = sqlc.arg(user_id)
  and (
    sqlc.narg(before_created_at)::timestamptz is null
    or (a.created_at, a.id) < (sqlc.narg(before_created_at)::timestamptz, sqlc.narg(before_id)::uuid)
  )
order by a.created_at desc, a.id desc
limit sqlc.arg(page_size);

-- name: ListForApprover :many
select *
from approvals a
where a.requester_id <> sqlc.arg(user_id)
  and (a.status = 'pending') = sqlc.arg(pending)::boolean
  and (
    a.decided_by = sqlc.arg(user_id)
    or (a.approver_id = sqlc.arg(user_id) and sqlc.arg(role)::text in ('head', 'admin'))
    or (a.approver_id is null and sqlc.arg(role)::text = 'admin')
  )
  and (
    sqlc.narg(before_created_at)::timestamptz is null
    or (a.created_at, a.id) < (sqlc.narg(before_created_at)::timestamptz, sqlc.narg(before_id)::uuid)
  )
order by a.created_at desc, a.id desc
limit sqlc.arg(page_size);

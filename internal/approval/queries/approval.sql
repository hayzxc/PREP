-- name: InsertApproval :one
insert into approvals (id, requester_id, approver_id, approver_division_id, subject_type, subject_id, title, description)
values ($1, $2, $3, $4, $5, $6, $7, $8)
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

-- name: ReleaseIneligibleApprover :many
update approvals a
set approver_id = null
from users u
where u.id = sqlc.arg(user_id)::uuid and a.approver_id = u.id
  and a.status = 'pending' and a.approver_division_id is not null
  and not (u.is_active and (u.role = 'admin' or (u.role = 'head' and u.division_id = a.approver_division_id)))
returning a.*;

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

-- name: LockApprovalUsers :many
select u.id, u.role, u.division_id, u.is_active
from users u
where u.id = sqlc.arg(actor_id)
  or u.id = (select a.requester_id from approvals a where a.id = sqlc.arg(approval_id))
  or u.id = (select a.approver_id from approvals a where a.id = sqlc.arg(approval_id))
  or (u.role = 'admin' and u.is_active)
order by (u.role = 'admin' and u.is_active) desc, u.id
for share of u;

-- name: ListOpenApproverIDs :many
select id
from users
where is_active and id <> sqlc.arg(requester_id)
  and (role = 'admin' or (role = 'head' and division_id = sqlc.narg(division_id)::uuid))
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
    or (sqlc.arg(role)::text = 'admin' and (a.approver_id is null or a.approver_id = sqlc.arg(user_id)))
    or (sqlc.arg(role)::text = 'head' and a.approver_id = sqlc.arg(user_id) and a.approver_division_id is null)
    or (
      sqlc.arg(role)::text = 'head'
      and a.approver_division_id = sqlc.narg(division_id)::uuid
      and (a.approver_id is null or a.approver_id = sqlc.arg(user_id))
    )
  )
  and (
    sqlc.narg(before_created_at)::timestamptz is null
    or (a.created_at, a.id) < (sqlc.narg(before_created_at)::timestamptz, sqlc.narg(before_id)::uuid)
  )
order by a.created_at desc, a.id desc
limit sqlc.arg(page_size);

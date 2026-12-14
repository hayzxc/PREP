-- name: InsertAuditLog :exec
insert into audit_logs (actor_id, action, target_type, target_id, detail)
values ($1, $2, $3, $4, $5);

-- name: ListAuditLogs :many
select id, actor_id, action, target_type, target_id, detail, created_at
from audit_logs
where sqlc.narg(before)::bigint is null or id < sqlc.narg(before)::bigint
order by id desc
limit sqlc.arg(page_size);

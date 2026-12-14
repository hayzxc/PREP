-- name: InsertNotifications :exec
insert into notifications (id, user_id, type, payload)
select unnest(sqlc.arg(ids)::uuid[]), unnest(sqlc.arg(user_ids)::uuid[]), sqlc.arg(type)::text, sqlc.arg(payload)::jsonb;

-- name: GetNotificationCursor :one
select id, created_at
from notifications
where id = $1 and user_id = $2;

-- name: ListNotifications :many
select id, type, payload, read_at, created_at
from notifications
where user_id = sqlc.arg(user_id)
  and (
    sqlc.narg(before_created_at)::timestamptz is null
    or (created_at, id) < (sqlc.narg(before_created_at)::timestamptz, sqlc.narg(before_id)::uuid)
  )
order by created_at desc, id desc
limit sqlc.arg(page_size);

-- name: MarkNotificationsRead :execrows
update notifications
set read_at = now()
where user_id = sqlc.arg(user_id)
  and id = any(sqlc.arg(ids)::uuid[])
  and read_at is null;

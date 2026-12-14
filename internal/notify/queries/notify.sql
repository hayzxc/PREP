-- name: ListNotifications :many
select id, user_id, type, payload, read_at, created_at
from notifications
where user_id = $1
order by created_at desc, id
limit 50;

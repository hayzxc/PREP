-- name: GetAvatarID :one
select avatar_id
from users
where id = $1;

-- name: GetAvatarIDForUpdate :one
select avatar_id
from users
where id = $1
for no key update;

-- name: SetAvatarID :exec
update users
set avatar_id = $2
where id = $1;

-- name: GetLoginUser :one
select id, password_hash, is_active
from users
where email = $1;

-- name: CreateSession :execrows
insert into sessions (id, user_id, token_hash, expires_at)
select sqlc.arg(id)::uuid, u.id, sqlc.arg(token_hash)::bytea, sqlc.arg(expires_at)::timestamptz
from users u
where u.id = sqlc.arg(user_id) and u.is_active and u.password_hash = sqlc.arg(password_hash)
for share of u;

-- name: GetSessionActor :one
select s.id as session_id, u.id, u.division_id, u.role
from sessions s
join users u on u.id = s.user_id
where s.token_hash = $1
  and s.revoked_at is null
  and s.expires_at > now()
  and u.is_active;

-- name: RevokeSession :exec
update sessions
set revoked_at = now()
where token_hash = $1 and revoked_at is null;

-- name: GetProfile :one
select id, name, email, role, division_id, avatar_id
from users
where id = $1;

-- name: GetPasswordHash :one
select password_hash
from users
where id = $1;

-- name: ChangePassword :execrows
update users
set password_hash = sqlc.arg(new_hash)
where id = sqlc.arg(id) and password_hash = sqlc.arg(current_hash) and is_active;

-- name: RevokeOtherSessions :many
update sessions
set revoked_at = now()
where user_id = sqlc.arg(user_id) and id <> sqlc.arg(current_id) and revoked_at is null
returning id;

-- name: ListDivisions :many
select id, name
from divisions
order by name, id;

-- name: CreateDivision :one
insert into divisions (id, name)
values ($1, $2)
returning id, name;

-- name: GetDivisionForUpdate :one
select id, name
from divisions
where id = $1
for update;

-- name: RenameDivision :one
update divisions
set name = $2
where id = $1
returning id, name;

-- name: DivisionExists :one
select exists (select 1 from divisions where id = $1);

-- name: ListUsers :many
select id, name, email, role, division_id, is_active, created_at, avatar_id
from users
where sqlc.narg(division_id)::uuid is null or division_id = sqlc.narg(division_id)::uuid
order by name, id;

-- name: GetUserForUpdate :one
select id, name, email, role, division_id, is_active, created_at, avatar_id
from users
where id = $1
for no key update;

-- name: CreateUser :one
insert into users (id, division_id, name, email, password_hash, role)
values ($1, $2, $3, $4, $5, $6)
returning id, name, email, role, division_id, is_active, created_at, avatar_id;

-- name: UpdateUser :one
update users
set name = $2, role = $3, division_id = $4, is_active = $5
where id = $1
returning id, name, email, role, division_id, is_active, created_at, avatar_id;

-- name: RevokeUserSessions :exec
update sessions
set revoked_at = now()
where user_id = $1 and revoked_at is null;

-- name: ActiveAdminExists :one
select exists (select 1 from users where role = 'admin' and is_active);

-- name: LockActiveAdmins :many
select id
from users
where role = 'admin' and is_active
order by id
for no key update;

-- name: LockActor :exec
select 1 from users where id = $1 for key share;

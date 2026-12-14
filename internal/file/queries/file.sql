-- name: GetFile :one
select id, owner_id, original_name, storage_key, size_bytes, mime_type, created_at, revoked_at
from files
where id = $1;

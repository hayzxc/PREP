-- name: GetConversation :one
select id, type, name, division_id, dm_key, created_at
from conversations
where id = $1;

-- name: GetTask :one
select id, created_by, division_id, title, description, priority, due_at, created_at
from tasks
where id = $1;

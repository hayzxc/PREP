-- name: CanViewTask :one
select exists (
  select 1
  from tasks t
  join users u on u.id = sqlc.arg(user_id)::uuid
  where t.id = sqlc.arg(task_id)::uuid
    and u.is_active
    and (
      u.role = 'admin'
      or (u.role = 'head' and u.division_id = t.division_id)
      or (u.role = 'staff' and exists (
        select 1 from task_assignees ta where ta.task_id = t.id and ta.user_id = u.id
      ))
    )
);

-- name: LockAssigneeCandidates :many
select id, role, division_id, is_active
from users
where id = any(sqlc.arg(ids)::uuid[])
for share;

-- name: CreateTask :one
insert into tasks (id, created_by, division_id, title, description, priority, due_at)
values ($1, $2, $3, $4, $5, $6, $7)
returning id, created_by, division_id, title, description, priority, due_at, created_at;

-- name: InsertAssignee :exec
insert into task_assignees (task_id, user_id)
values ($1, $2);

-- name: InsertHistory :exec
insert into task_history (task_id, assignee_id, actor_id, from_status, to_status, note)
values ($1, $2, $3, $4, $5, $6);

-- name: GetTask :one
select id, created_by, division_id, title, description, priority, due_at, created_at
from tasks
where id = $1;

-- name: GetTaskForShare :one
select id, created_by, division_id, title, description, priority, due_at, created_at
from tasks
where id = $1
for share;

-- name: GetTaskForUpdate :one
select id, created_by, division_id, title, description, priority, due_at, created_at
from tasks
where id = $1
for update;

-- name: UpdateTask :one
update tasks
set title = $2, description = $3, priority = $4, due_at = $5
where id = $1
returning id, created_by, division_id, title, description, priority, due_at, created_at;

-- name: CountOpenAssignees :one
select count(*)
from task_assignees
where task_id = $1 and status not in ('done', 'cancelled');

-- name: ListTasksAssignedTo :many
select t.id, t.created_by, t.division_id, t.title, t.description, t.priority, t.due_at, t.created_at
from tasks t
join task_assignees ta on ta.task_id = t.id
where ta.user_id = $1
order by t.created_at desc, t.id desc;

-- name: ListTasksCreatedBy :many
select id, created_by, division_id, title, description, priority, due_at, created_at
from tasks
where division_id = $1 and created_by = $2
order by created_at desc, id desc;

-- name: ListTasksInDivision :many
select id, created_by, division_id, title, description, priority, due_at, created_at
from tasks
where division_id = $1
order by created_at desc, id desc;

-- name: ListAllTasks :many
select id, created_by, division_id, title, description, priority, due_at, created_at
from tasks
order by created_at desc, id desc;

-- name: ListAssignees :many
select ta.task_id, ta.user_id, u.name, ta.status, ta.updated_at,
  (t.due_at is not null and t.due_at < now() and ta.status not in ('done', 'cancelled'))::boolean as overdue
from task_assignees ta
join tasks t on t.id = ta.task_id
join users u on u.id = ta.user_id
where ta.task_id = any(sqlc.arg(task_ids)::uuid[])
order by ta.task_id, u.name, ta.user_id;

-- name: GetAssigneeForUpdate :one
select task_id, user_id, status, updated_at
from task_assignees
where task_id = $1 and user_id = $2
for update;

-- name: UpdateAssigneeStatus :exec
update task_assignees
set status = $3, updated_at = now()
where task_id = $1 and user_id = $2;

-- name: ListReviewers :many
select id
from users
where is_active
  and ((role = 'head' and division_id = sqlc.arg(division_id)) or (role = 'admin' and id = sqlc.arg(created_by)))
order by id;

-- name: InsertComment :one
with c as (
  insert into task_comments (id, task_id, user_id, body)
  values ($1, $2, $3, $4)
  returning id, user_id, body, created_at
)
select c.id, c.user_id, u.name as user_name, c.body, c.created_at
from c
join users u on u.id = c.user_id;

-- name: ListComments :many
select c.id, c.user_id, u.name as user_name, c.body, c.created_at
from task_comments c
join users u on u.id = c.user_id
where c.task_id = $1
order by c.created_at, c.id;

-- name: ListHistory :many
select h.id, h.assignee_id, h.actor_id, a.name as actor_name, h.from_status, h.to_status, h.note, h.created_at
from task_history h
join users a on a.id = h.actor_id
where h.task_id = $1
order by h.id;

-- name: ListTaskFiles :many
select f.id, f.original_name, f.size_bytes
from task_files tf
join files f on f.id = tf.file_id
where tf.task_id = $1 and f.revoked_at is null
order by f.created_at, f.id;

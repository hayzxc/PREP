-- name: GetFile :one
select id, owner_id, original_name, storage_key, size_bytes, mime_type, created_at, revoked_at
from files
where id = $1;

-- name: InsertFile :one
insert into files (id, owner_id, original_name, storage_key, size_bytes, mime_type)
values ($1, $2, $3, $4, $5, $6)
returning id, owner_id, original_name, storage_key, size_bytes, mime_type, created_at, revoked_at;

-- name: InsertFileRecipient :exec
insert into file_recipients (file_id, user_id)
values ($1, $2);

-- name: InsertMessageFile :exec
insert into message_files (message_id, file_id)
values ($1, $2);

-- name: InsertTaskFile :exec
insert into task_files (task_id, file_id)
values ($1, $2);

-- name: InsertFileDownload :exec
insert into file_downloads (file_id, user_id)
values ($1, $2);

-- name: ListActiveUserIDs :many
select id
from users
where id = any(@ids::uuid[]) and is_active;

-- name: GetConversationType :one
select type
from conversations
where id = $1;

-- name: LockTaskDivision :one
select division_id
from tasks
where id = $1
for share;

-- name: LockTaskAssignees :many
select user_id, status
from task_assignees
where task_id = $1
order by user_id
for share;

-- name: ManagesTasksOf :one
select exists (
  select 1
  from users
  where id = @user_id and is_active and (role = 'admin' or (role = 'head' and division_id = @division_id))
) as manages;

-- name: HasRecipientOrChannelAccess :one
select coalesce(exists (
  select 1
  from file_recipients fr
  where fr.file_id = @file_id and fr.user_id = @user_id and fr.revoked_at is null
) or exists (
  select 1
  from message_files mf
  join messages m on m.id = mf.message_id
  join conversations c on c.id = m.conversation_id
  join conversation_members cm on cm.conversation_id = c.id
  where mf.file_id = @file_id and cm.user_id = @user_id and c.type <> 'dm'
), false)::boolean as allowed;

-- name: ListFileTaskIDs :many
select task_id
from task_files
where file_id = $1
order by task_id;

-- name: GetMessageFileID :one
select file_id
from message_files
where message_id = $1
order by file_id
limit 1;

-- name: ListFileMessageIDs :many
select message_id
from message_files
where file_id = $1
order by message_id;

-- name: ListFileRecipients :many
select user_id, revoked_at
from file_recipients
where file_id = $1
order by user_id;

-- name: ListFileDownloads :many
select user_id, downloaded_at
from file_downloads
where file_id = $1
order by id;

-- name: GetFileRecipient :one
select file_id, user_id, revoked_at
from file_recipients
where file_id = $1 and user_id = $2;

-- name: RevokeFile :execrows
update files
set revoked_at = now()
where id = $1 and revoked_at is null;

-- name: RevokeFileRecipient :execrows
update file_recipients
set revoked_at = now()
where file_id = $1 and user_id = $2 and revoked_at is null;

-- name: LockStorageKey :exec
select pg_advisory_xact_lock(hashtextextended(@storage_key::text, 0));

-- name: StorageKeyExists :one
select exists (
  select 1
  from files
  where storage_key = @storage_key
);

-- name: ListFileAudience :many
select fr.user_id
from file_recipients fr
where fr.file_id = @file_id and fr.revoked_at is null and fr.user_id <> @owner_id
union
select cm.user_id
from message_files mf
join messages m on m.id = mf.message_id
join conversation_members cm on cm.conversation_id = m.conversation_id
where mf.file_id = @file_id
  and cm.user_id <> @owner_id
  and not exists (
    select 1
    from file_recipients revoked
    where revoked.file_id = mf.file_id and revoked.user_id = cm.user_id and revoked.revoked_at is not null
  );

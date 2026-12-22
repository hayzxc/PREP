-- name: GetConversation :one
select id, type, name, division_id, dm_key, is_default, created_at
from conversations
where id = $1;

-- name: LockConversation :one
select id
from conversations
where id = $1
for update;

-- name: IsMember :one
select exists (
  select 1 from conversation_members
  where conversation_id = $1 and user_id = $2
);

-- name: CanPost :one
select exists (
  select 1
  from conversation_members m
  join users u on u.id = m.user_id
  where m.conversation_id = $1 and m.user_id = $2 and u.is_active
);

-- name: ListConversationsForUser :many
select
  c.id,
  c.type,
  c.name,
  c.division_id,
  c.is_default,
  c.created_at,
  m.last_read_message_id,
  coalesce((
    select max(msg.id) from messages msg where msg.conversation_id = c.id
  ), 0)::bigint as last_message_id,
  (
    select count(*) from messages msg
    where msg.conversation_id = c.id
      and msg.sender_id <> m.user_id
      and msg.id > coalesce(m.last_read_message_id, 0)
  )::bigint as unread_count
from conversation_members m
join conversations c on c.id = m.conversation_id
where m.user_id = sqlc.arg(user_id)
  and (sqlc.narg(conversation_id)::uuid is null or c.id = sqlc.narg(conversation_id)::uuid)
order by last_message_id desc, c.created_at desc, c.id;

-- name: ListMembersOfUserConversations :many
select m.conversation_id, m.user_id
from conversation_members m
where m.conversation_id in (
  select own.conversation_id from conversation_members own where own.user_id = $1
)
order by m.conversation_id, m.user_id;

-- name: ListMemberIDs :many
select user_id
from conversation_members
where conversation_id = $1
order by user_id;

-- name: InsertConversation :one
insert into conversations (id, type, name, division_id)
values ($1, $2, $3, $4)
returning id, type, name, division_id, is_default, created_at;

-- name: InsertDM :one
insert into conversations (id, type, dm_key)
values ($1, 'dm', $2)
on conflict (dm_key) do nothing
returning id;

-- name: GetDMByKey :one
select id
from conversations
where dm_key = $1;

-- name: AddMember :execrows
insert into conversation_members (conversation_id, user_id)
values ($1, $2)
on conflict do nothing;

-- name: RemoveMember :execrows
delete from conversation_members
where conversation_id = $1 and user_id = $2;

-- name: GetDivisionName :one
select name
from divisions
where id = $1;

-- name: InsertDefaultChannel :exec
insert into conversations (id, type, name, division_id, is_default)
values ($1, 'division', $2, $3, true)
on conflict (division_id) where is_default do nothing;

-- name: RenameDefaultChannel :exec
update conversations
set name = sqlc.arg(name)
where division_id = sqlc.arg(division_id)
  and is_default
  and name is distinct from sqlc.arg(name);

-- name: GetDefaultChannelID :one
select id
from conversations
where division_id = $1 and is_default;

-- name: RemoveFromOtherDivisionChannels :many
delete from conversation_members m
using conversations c
where c.id = m.conversation_id
  and m.user_id = sqlc.arg(user_id)
  and c.type = 'division'
  and c.division_id is distinct from sqlc.narg(division_id)::uuid
returning m.conversation_id;

-- name: AddToDefaultChannel :many
insert into conversation_members (conversation_id, user_id)
select c.id, sqlc.arg(user_id)
from conversations c
where c.division_id = sqlc.arg(division_id) and c.is_default
on conflict do nothing
returning conversation_id;

-- name: GetMessageIDByClientID :one
select id
from messages
where sender_id = $1 and conversation_id = $2 and client_msg_id = $3;

-- name: MessageInConversation :one
select exists (
  select 1 from messages where id = $1 and conversation_id = $2
);

-- name: InsertMessage :one
insert into messages (conversation_id, sender_id, reply_to, body, client_msg_id)
values ($1, $2, $3, $4, $5)
on conflict (sender_id, conversation_id, client_msg_id) do nothing
returning id;

-- name: GetMessage :one
select id, conversation_id, sender_id, reply_to, body, client_msg_id, created_at
from messages
where id = $1;

-- name: ListLatestMessages :many
select id, conversation_id, sender_id, reply_to, body, client_msg_id, created_at
from messages
where conversation_id = $1
order by id desc
limit sqlc.arg(row_limit);

-- name: ListMessagesBefore :many
select id, conversation_id, sender_id, reply_to, body, client_msg_id, created_at
from messages
where conversation_id = $1 and id < sqlc.arg(before)
order by id desc
limit sqlc.arg(row_limit);

-- name: ListMessagesAfter :many
select id, conversation_id, sender_id, reply_to, body, client_msg_id, created_at
from messages
where conversation_id = $1 and id > sqlc.arg(after)
order by id asc
limit sqlc.arg(row_limit);

-- name: ListMessageFiles :many
select
  mf.message_id,
  f.id,
  f.original_name,
  f.size_bytes,
  f.owner_id,
  f.revoked_at,
  coalesce(
    array_agg(fr.user_id) filter (where fr.user_id is not null),
    '{}'
  )::uuid[] as revoked_for
from message_files mf
join files f on f.id = mf.file_id
left join file_recipients fr on fr.file_id = f.id and fr.revoked_at is not null
where mf.message_id = any(sqlc.arg(message_ids)::bigint[])
group by mf.message_id, f.id
order by mf.message_id, f.created_at, f.id;

-- name: AdvanceLastRead :one
update conversation_members
set last_read_message_id = sqlc.arg(message_id)::bigint
where conversation_id = sqlc.arg(conversation_id)
  and user_id = sqlc.arg(user_id)
  and (last_read_message_id is null or last_read_message_id < sqlc.arg(message_id)::bigint)
returning last_read_message_id;

-- name: GetLastRead :one
select last_read_message_id
from conversation_members
where conversation_id = $1 and user_id = $2;

-- name: ListAllChannels :many
select id, type, name, division_id, is_default, created_at
from conversations
where type <> 'dm'
order by is_default desc, name, created_at, id;

-- name: ListMembersOfAllChannels :many
select m.conversation_id, m.user_id
from conversation_members m
join conversations c on c.id = m.conversation_id
where c.type <> 'dm'
order by m.conversation_id, m.user_id;

-- name: GetUsersForShare :many
select id, division_id, role, is_active
from users
where id = any(sqlc.arg(ids)::uuid[])
order by (role = 'admin' and is_active) desc, id
for share;

-- name: GetActiveSessionExpiry :one
select s.expires_at
from sessions s
join users u on u.id = s.user_id
where s.id = $1
  and s.user_id = $2
  and s.revoked_at is null
  and s.expires_at > now()
  and u.is_active;

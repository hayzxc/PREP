# Database

PostgreSQL. ID bertipe `uuid` dibuat oleh aplikasi. Skema di bawah adalah migrasi pertama.

```sql
create table divisions (
  id uuid primary key,
  name text not null unique
);

create table users (
  id uuid primary key,
  division_id uuid references divisions(id),
  name text not null,
  email text not null unique,
  password_hash text not null,
  role text not null check (role in ('admin','head','staff')),
  is_active boolean not null default true,
  created_at timestamptz not null default now(),
  check (role = 'admin' or division_id is not null)
);

create table sessions (
  id uuid primary key,
  user_id uuid not null references users(id),
  token_hash bytea not null unique,
  expires_at timestamptz not null,
  revoked_at timestamptz
);

create table conversations (
  id uuid primary key,
  type text not null check (type in ('dm','division','cross')),
  name text,
  division_id uuid references divisions(id),
  dm_key text unique,
  created_at timestamptz not null default now(),
  check ((type = 'dm') = (dm_key is not null)),
  check ((type = 'division') = (division_id is not null))
);

create table conversation_members (
  conversation_id uuid not null references conversations(id),
  user_id uuid not null references users(id),
  last_read_message_id bigint,
  primary key (conversation_id, user_id)
);

create table messages (
  id bigint generated always as identity primary key,
  conversation_id uuid not null references conversations(id),
  sender_id uuid not null references users(id),
  reply_to bigint references messages(id),
  body text,
  client_msg_id uuid not null,
  created_at timestamptz not null default now(),
  unique (sender_id, conversation_id, client_msg_id)
);
create index on messages (conversation_id, id desc);

create table tasks (
  id uuid primary key,
  created_by uuid not null references users(id),
  division_id uuid not null references divisions(id),
  title text not null,
  description text,
  priority text not null default 'normal' check (priority in ('low','normal','high')),
  due_at timestamptz,
  created_at timestamptz not null default now()
);

create table task_assignees (
  task_id uuid not null references tasks(id),
  user_id uuid not null references users(id),
  status text not null default 'assigned'
    check (status in ('assigned','in_progress','review','done','cancelled')),
  updated_at timestamptz not null default now(),
  primary key (task_id, user_id)
);

create table task_comments (
  id uuid primary key,
  task_id uuid not null references tasks(id),
  user_id uuid not null references users(id),
  body text not null,
  created_at timestamptz not null default now()
);

create table task_history (
  id bigint generated always as identity primary key,
  task_id uuid not null references tasks(id),
  assignee_id uuid not null references users(id),
  actor_id uuid not null references users(id),
  from_status text,
  to_status text not null,
  note text,
  created_at timestamptz not null default now()
);

create table files (
  id uuid primary key,
  owner_id uuid not null references users(id),
  original_name text not null,
  storage_key text not null unique,
  size_bytes bigint not null,
  mime_type text not null,
  created_at timestamptz not null default now(),
  revoked_at timestamptz
);

create table message_files (
  message_id bigint not null references messages(id),
  file_id uuid not null references files(id),
  primary key (message_id, file_id)
);

create table file_recipients (
  file_id uuid not null references files(id),
  user_id uuid not null references users(id),
  revoked_at timestamptz,
  primary key (file_id, user_id)
);

create table file_downloads (
  id bigint generated always as identity primary key,
  file_id uuid not null references files(id),
  user_id uuid not null references users(id),
  downloaded_at timestamptz not null default now()
);

create table task_files (
  task_id uuid not null references tasks(id),
  file_id uuid not null references files(id),
  primary key (task_id, file_id)
);

create table notifications (
  id uuid primary key,
  user_id uuid not null references users(id),
  type text not null,
  payload jsonb not null,
  read_at timestamptz,
  created_at timestamptz not null default now()
);
create index on notifications (user_id, created_at desc);

create table audit_logs (
  id bigint generated always as identity primary key,
  actor_id uuid references users(id),
  action text not null,
  target_type text not null,
  target_id text not null,
  detail jsonb,
  created_at timestamptz not null default now()
);
```

## Migrasi berikutnya

`00002_default_division_channel.sql`:

```sql
alter table conversations add column is_default boolean not null default false;
alter table conversations add constraint conversations_default_is_division check (not is_default or type = 'division');
create unique index conversations_default_division_key on conversations (division_id) where is_default;
```

## Aturan data

- `conversations.is_default` menandai channel divisi otomatis. Satu divisi punya tepat satu channel otomatis; channel divisi lain adalah channel tambahan.

- `conversations.dm_key` berisi dua `user_id` yang diurutkan dan digabung dengan `:`.
- `message_files` memungkinkan satu file menempel di beberapa pesan DM.
- `file_recipients` memberi izin untuk kiriman langsung ke user. `file_downloads` hanya catatan.
- User tidak dihapus, hanya dinonaktifkan (`is_active = false`).
- Saat menyimpan pesan, kunci baris percakapan (`select ... for update`) dalam transaksi yang sama. Ini menjaga urutan `messages.id` per percakapan sehingga pengambilan pesan dengan `after` tidak melewatkan pesan.

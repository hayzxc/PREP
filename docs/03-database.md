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

`00003_hris.sql`:

```sql
alter table users drop constraint users_role_check;
alter table users add constraint users_role_check check (role in ('admin','hr','head','staff'));

create table employee_profiles (
  user_id uuid primary key references users(id),
  employee_code text unique,
  job_title text,
  employment_status text not null default 'active' check (employment_status in ('active','probation','resigned','terminated')),
  joined_at date,
  phone text,
  address text,
  bank_name text,
  bank_account text,
  base_salary bigint not null default 0,
  allowances bigint not null default 0,
  annual_leave_days int not null default 12 check (annual_leave_days between 0 and 365),
  updated_at timestamptz not null default now()
);

create table employee_mutations (
  id uuid primary key,
  user_id uuid not null references users(id),
  from_division_id uuid references divisions(id),
  to_division_id uuid references divisions(id),
  from_job_title text,
  to_job_title text,
  effective_date date not null,
  reason text,
  created_by uuid not null references users(id),
  created_at timestamptz not null default now()
);
create index on employee_mutations (user_id, effective_date desc);

create table attendance_logs (
  id uuid primary key,
  user_id uuid not null references users(id),
  work_date date not null,
  clock_in_at timestamptz,
  clock_out_at timestamptz,
  status text not null default 'present' check (status in ('present','late','absent','leave')),
  note text,
  unique (user_id, work_date)
);
create index on attendance_logs (work_date desc, user_id);

create table leave_balances (
  user_id uuid not null references users(id),
  year int not null,
  leave_type text not null check (leave_type in ('annual','sick','unpaid','other')),
  total_days int not null default 0,
  used_days int not null default 0,
  primary key (user_id, year, leave_type)
);

create table leave_requests (
  id uuid primary key,
  user_id uuid not null references users(id),
  division_id uuid references divisions(id),
  leave_type text not null check (leave_type in ('annual','sick','unpaid','other')),
  start_date date not null,
  end_date date not null,
  days_count int not null,
  reason text not null,
  status text not null default 'pending' check (status in ('pending','approved','rejected','cancelled')),
  reviewed_by uuid references users(id),
  reviewed_at timestamptz,
  review_note text,
  created_at timestamptz not null default now()
);
create index on leave_requests (user_id, created_at desc);
create index on leave_requests (status, created_at desc);

create table payroll_periods (
  id uuid primary key,
  period_month text not null unique,
  status text not null default 'draft' check (status in ('draft','finalized')),
  created_by uuid not null references users(id),
  finalized_by uuid references users(id),
  finalized_at timestamptz,
  created_at timestamptz not null default now()
);

create table payroll_items (
  id uuid primary key,
  period_id uuid not null references payroll_periods(id),
  user_id uuid not null references users(id),
  base_salary bigint not null default 0,
  allowances bigint not null default 0,
  overtime_pay bigint not null default 0,
  deductions bigint not null default 0,
  net_salary bigint not null default 0,
  note text,
  updated_at timestamptz not null default now(),
  unique (period_id, user_id)
);
```

`00004_approvals.sql`:

```sql
create table approvals (
  id uuid primary key,
  requester_id uuid not null references users(id),
  approver_id uuid references users(id),
  subject_type text not null default 'general',
  subject_id uuid,
  title text not null,
  description text,
  status text not null default 'pending'
    check (status in ('pending','approved','rejected','cancelled')),
  decided_by uuid references users(id),
  decided_at timestamptz,
  created_at timestamptz not null default now(),
  check (approver_id <> requester_id),
  check (decided_by <> requester_id),
  check ((subject_type = 'general') = (subject_id is null)),
  check ((status in ('approved','rejected')) = (decided_by is not null and decided_at is not null))
);
create index on approvals (requester_id, created_at desc);
create index on approvals (approver_id, created_at desc);
create unique index approvals_pending_subject_key on approvals (subject_type, subject_id) where status = 'pending';

create table approval_history (
  id bigint generated always as identity primary key,
  approval_id uuid not null references approvals(id),
  actor_id uuid not null references users(id),
  from_status text,
  to_status text not null,
  note text,
  created_at timestamptz not null default now()
);
create index on approval_history (approval_id, id);
```

`00005_user_avatars.sql`:

```sql
alter table users add column avatar_id uuid;
create index on leave_requests (start_date, end_date) where status = 'approved';
```

`00006_payroll_item_snapshots.sql`:

```sql
alter table payroll_items
  add column employee_name text,
  add column employee_code text,
  add column job_title text,
  add column division_name text,
  add column bank_name text,
  add column bank_account text;

update payroll_items pi
set employee_name = u.name,
    employee_code = ep.employee_code,
    job_title = ep.job_title,
    division_name = d.name,
    bank_name = ep.bank_name,
    bank_account = ep.bank_account
from payroll_periods pp, users u
left join divisions d on d.id = u.division_id
left join employee_profiles ep on ep.user_id = u.id
where pp.id = pi.period_id and pp.status = 'finalized' and u.id = pi.user_id;
```

`00007_approval_divisions.sql`:

```sql
alter table approvals add column approver_division_id uuid references divisions(id);
create index on approvals (approver_division_id, created_at desc) where approver_id is null;

update approvals a
set approver_division_id = lr.division_id
from leave_requests lr
where a.subject_type = 'leave_request' and a.subject_id = lr.id
  and a.status = 'pending' and a.approver_id is not null;

update approvals a
set approver_id = null
from users u
where u.id = a.approver_id and a.status = 'pending' and a.approver_division_id is not null
  and not (u.is_active and (u.role = 'admin' or (u.role = 'head' and u.division_id = a.approver_division_id)));
```

## Aturan data

- `conversations.is_default` menandai channel divisi otomatis. Satu divisi punya tepat satu channel otomatis; channel divisi lain adalah channel tambahan.

- `conversations.dm_key` berisi dua `user_id` yang diurutkan dan digabung dengan `:`.
- `message_files` memungkinkan satu file menempel di beberapa pesan DM.
- `file_recipients` memberi izin untuk kiriman langsung ke user. `file_downloads` hanya catatan.
- `users.avatar_id` menentukan nama objek foto di penyimpanan (`avatar-<id>`). Nilainya berubah setiap kali foto diganti.
- `leave_requests` terhubung ke `approvals` lewat `subject_type = 'leave_request'` dan `subject_id`.
- `approvals.approver_division_id` diisi untuk cuti dan izin yang diajukan staff dan HR: divisi pengaju saat mengajukan. Kosong untuk pengajuan umum dan pengajuan kepala divisi. Jika terisi sedangkan `approver_id` kosong, pengajuan diputuskan admin aktif atau kepala aktif divisi itu. Pengajuan yang dilepas oleh migrasi 7 tidak mendapat riwayat atau notifikasi.
- Urutan kunci: baris `users` (admin aktif dulu, lalu user lain, masing-masing urut `id`), baru baris `approvals`. Perubahan akun mengunci `users` dengan `for no key update` supaya insert yang merujuk user itu (notifikasi, riwayat, audit) tidak ikut menunggu.
- Kolom salinan di `payroll_items` (nama sampai rekening) diisi saat finalisasi. `employee_name` kosong berarti salinan belum ada, sehingga data terkini yang dipakai; selain itu kolom kosong berarti datanya memang kosong saat finalisasi.
- `employee_profiles.annual_leave_days` adalah jatah cuti per tahun. User tanpa baris profil dianggap berjatah 12 hari. `leave_balances` tidak dipakai.
- Nominal gaji disimpan dalam rupiah utuh (`bigint`).
- User tidak dihapus, hanya dinonaktifkan (`is_active = false`).
- Saat menyimpan pesan, kunci baris percakapan (`select ... for update`) dalam transaksi yang sama. Ini menjaga urutan `messages.id` per percakapan sehingga pengambilan pesan dengan `after` tidak melewatkan pesan.

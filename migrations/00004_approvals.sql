-- +goose Up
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

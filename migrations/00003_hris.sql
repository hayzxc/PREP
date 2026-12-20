-- +goose Up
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

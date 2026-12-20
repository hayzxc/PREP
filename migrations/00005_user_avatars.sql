-- +goose Up
alter table users add column avatar_id uuid;
create index on leave_requests (start_date, end_date) where status = 'approved';

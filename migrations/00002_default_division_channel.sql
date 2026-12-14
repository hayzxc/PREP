-- +goose Up
alter table conversations add column is_default boolean not null default false;
alter table conversations add constraint conversations_default_is_division check (not is_default or type = 'division');
create unique index conversations_default_division_key on conversations (division_id) where is_default;

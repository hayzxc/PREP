-- +goose Up
alter table employee_profiles add column annual_leave_days int not null default 12
  constraint employee_profiles_annual_leave_days_check check (annual_leave_days between 0 and 365);

-- +goose Down
alter table employee_profiles drop column annual_leave_days;

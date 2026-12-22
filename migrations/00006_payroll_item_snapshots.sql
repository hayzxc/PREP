-- +goose Up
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

-- +goose Down
alter table payroll_items
  drop column employee_name,
  drop column employee_code,
  drop column job_title,
  drop column division_name,
  drop column bank_name,
  drop column bank_account;

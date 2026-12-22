-- +goose Up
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

-- +goose Down
alter table approvals drop column approver_division_id;

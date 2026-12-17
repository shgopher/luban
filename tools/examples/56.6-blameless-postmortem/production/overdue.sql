INSERT INTO action_item (incident, action, owner, due_date, verify, kind)
VALUES ('支付回调超时', '补一条重复回调演练', 'platform', CURRENT_DATE - 1, '演练报告', 'prevent');

SELECT incident, action, owner, due_date, verify FROM overdue_action;
-- 失败路径 C：upsert 带主键但不带版本守卫，迟到的旧事件会把新状态覆盖回去。
USE luban616;
TRUNCATE TABLE order_state;
INSERT INTO order_state (order_id, status, version) VALUES (90001, 'paid', 2);

INSERT INTO order_state (order_id, status, version) VALUES (90001, 'created', 1) AS new
ON DUPLICATE KEY UPDATE status = new.status, version = new.version;
SELECT 'plain_upsert_old_event' AS case_name, order_id, status, version FROM order_state;

TRUNCATE TABLE order_state;
INSERT INTO order_state (order_id, status, version) VALUES (90001, 'paid', 2);
INSERT INTO order_state (order_id, status, version) VALUES (90001, 'created', 1) AS new
ON DUPLICATE KEY UPDATE
  status  = IF(new.version > order_state.version, new.status, order_state.status),
  version = GREATEST(order_state.version, new.version);
SELECT 'guarded_upsert_old_event' AS case_name, order_id, status, version FROM order_state;

INSERT INTO order_state (order_id, status, version) VALUES (90001, 'refunded', 3) AS new
ON DUPLICATE KEY UPDATE
  status  = IF(new.version > order_state.version, new.status, order_state.status),
  version = GREATEST(order_state.version, new.version);
SELECT 'guarded_upsert_new_event' AS case_name, order_id, status, version FROM order_state;

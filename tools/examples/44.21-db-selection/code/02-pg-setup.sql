-- 44.21 生产版 PoC：PostgreSQL 16.9，与 MySQL 同一组数据形状
CREATE TABLE users (
  id BIGINT PRIMARY KEY,
  name VARCHAR(64) NOT NULL
);

CREATE TABLE orders (
  id BIGINT PRIMARY KEY,
  user_id BIGINT NOT NULL,
  status SMALLINT NOT NULL,
  amount NUMERIC(10,2) NOT NULL,
  created_at TIMESTAMP NOT NULL
);
CREATE INDEX idx_user_status ON orders (user_id, status);

INSERT INTO users (id, name)
SELECT n, 'user-' || n FROM generate_series(1, 100000) AS n;

INSERT INTO orders (id, user_id, status, amount, created_at)
SELECT n, ((n-1) % 100000)+1, (n % 3)+1, (n % 50000)/100.0,
       TIMESTAMP '2026-01-01' + ((n % 180) || ' days')::INTERVAL
FROM generate_series(1, 200000) AS n;

ANALYZE users;
ANALYZE orders;

SELECT (SELECT COUNT(*) FROM users) AS users, (SELECT COUNT(*) FROM orders) AS orders;

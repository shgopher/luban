SET SESSION cte_max_recursion_depth = 100000;
USE engine441;
DROP TABLE IF EXISTS orders_btree;
CREATE TABLE orders_btree (
  id BIGINT NOT NULL AUTO_INCREMENT,
  user_id INT NOT NULL,
  amount DECIMAL(10,2) NOT NULL,
  note CHAR(80) NOT NULL DEFAULT "x",
  PRIMARY KEY (id),
  KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
-- seed 50000 rows via recursive CTE
INSERT INTO orders_btree (user_id, amount, note)
WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<50000)
SELECT (n % 5000)+1, n*1.00, REPEAT("a",80) FROM seq;
SELECT COUNT(*) AS rows_count FROM orders_btree;
-- point lookup via primary key: B+ tree root->leaf
EXPLAIN SELECT * FROM orders_btree WHERE id=43210;
-- secondary index lookup
EXPLAIN SELECT * FROM orders_btree WHERE user_id=3210;
-- index stats: B+ tree height, page size
SELECT PAGE_SIZE, INDEX_TYPE, PAGE_NO FROM information_schema.INNODB_TABLESPACES WHERE NAME="engine441/orders_btree";
SELECT NAME, PAGE_NO, TYPE, INDEX_ID FROM information_schema.INNODB_BUFFER_PAGE_LRU WHERE TABLE_NAME="orders_btree" LIMIT 5;
SHOW VARIABLES LIKE "innodb_page_size";

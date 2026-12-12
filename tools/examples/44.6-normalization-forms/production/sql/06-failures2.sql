-- 失败 2：列没有类型
CREATE TABLE t_no_type_46 (a INT, b, c INT);

-- 失败 3：非主键列写成 PK
CREATE TABLE t_pk_col_46 (a INT, b PK);

-- 失败 4：字符串字段存逗号分隔多值，想精确匹配只能 LIKE，索引帮不上
CREATE TABLE tags_nf2 (id INT PRIMARY KEY, tags VARCHAR(255));
INSERT INTO tags_nf2 VALUES (1,'go,mysql,sql'),(2,'go,redis');
SELECT * FROM tags_nf2 WHERE tags LIKE '%mysql%';              -- 子串命中 1 行
SELECT COUNT(*) AS exact_hits FROM tags_nf2 WHERE tags='go';   -- 精确匹配：0 行
SELECT COUNT(*) AS like_hits  FROM tags_nf2 WHERE tags LIKE '%go%';  -- LIKE 命中 2 行（都不等于 'go'）

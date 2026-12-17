-- 失败路径 A：CSV 是 CRLF 换行，LOAD 却写了 '\n'。
-- 现象：每行最后一列 Item 末尾多一个 \r，Item='NONE' 匹配不到，过滤条件失效。
DROP TABLE IF EXISTS bread_basket_crlf;
CREATE TABLE bread_basket_crlf LIKE bread_basket;
LOAD DATA LOCAL INFILE '/tmp/bread_basket.csv'
INTO TABLE bread_basket_crlf
CHARACTER SET utf8mb4
FIELDS TERMINATED BY ','
LINES TERMINATED BY '\n'
IGNORE 1 ROWS (`Date`, `Time`, `Transaction`, `Item`);
SELECT COUNT(*) AS rows_total, SUM(Item = 'NONE') AS none_exact FROM bread_basket_crlf;
SELECT HEX(Item) AS hex_item, LENGTH(Item) AS item_len FROM bread_basket_crlf LIMIT 2;
DROP TABLE bread_basket_crlf;
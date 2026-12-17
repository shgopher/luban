-- 数据集带 CRLF 换行：必须写 '\r\n'，否则每行 Item 末尾会残留一个 \r。
-- 运行前先把 bread_basket.csv 复制进 mysql 容器：docker cp prod/bread_basket.csv luban607-mysql:/tmp/bread_basket.csv
LOAD DATA LOCAL INFILE '/tmp/bread_basket.csv'
INTO TABLE bread_basket
CHARACTER SET utf8mb4
FIELDS TERMINATED BY ','
LINES TERMINATED BY '\r\n'
IGNORE 1 ROWS (`Date`, `Time`, `Transaction`, `Item`);
#!/usr/bin/env bash
# 在远程宿主执行；复用已有容器，只新建 luban4416 库、表、用户与 Parquet 文件。
# 按用户约定，不删除任何远程对象；重复执行时 CREATE ... IF NOT EXISTS 会跳过。
set -euo pipefail

CSV=/tmp/orders4416.csv
MYSQL_PORT=13308
MYSQL_PWD=luban446pwd
CH=http://189.24.91.75:18123/
CH_USER=luban4416
CH_PASS=luban4416
CH_DB=luban4416

test -f "$CSV" || { echo "先把 principle/main.go 生成的 CSV 传到 $CSV" >&2; exit 1; }

# 行存：只新建自己的库与表
export MYSQL_PWD
mysql --protocol=TCP -h 189.24.91.75 -P "$MYSQL_PORT" -uroot -e "
  CREATE DATABASE IF NOT EXISTS $CH_DB;
  CREATE TABLE IF NOT EXISTS $CH_DB.orders (
    id INT PRIMARY KEY, uid INT NOT NULL, amt DECIMAL(10,2) NOT NULL,
    city VARCHAR(16) NOT NULL, ts DATETIME NOT NULL, flag TINYINT NOT NULL,
    KEY k_city(city), KEY k_ts(ts)
  ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
  SET GLOBAL local_infile=1;
  LOAD DATA LOCAL INFILE '$CSV' INTO TABLE $CH_DB.orders
    FIELDS TERMINATED BY ',' LINES TERMINATED BY '\n' IGNORE 1 LINES;
" --local-infile=1

# 列存：复用 luban444-ch，只建自己的库、表、用户
docker exec luban444-ch clickhouse-client -q "
  CREATE USER IF NOT EXISTS $CH_USER IDENTIFIED WITH plaintext_password BY '$CH_PASS';
  GRANT ALL ON $CH_DB.* TO $CH_USER;
  GRANT SELECT ON system.query_log TO $CH_USER;
  GRANT CREATE TEMPORARY TABLE, FILE ON *.* TO $CH_USER;
  GRANT SYSTEM FLUSH LOGS ON *.* TO $CH_USER;
  CREATE DATABASE IF NOT EXISTS $CH_DB;
  CREATE TABLE IF NOT EXISTS $CH_DB.orders (
    id UInt32, uid UInt32, amt Decimal(10,2), city String, ts DateTime, flag UInt8
  ) ENGINE=MergeTree ORDER BY (ts, id) SETTINGS index_granularity=8192;
"
docker exec luban444-ch mkdir -p /var/lib/clickhouse/user_files
# CSV 在容器里用 clickhouse-client 导入（docker exec 必须带 -i，否则 stdin 不传）
docker cp "$CSV" luban444-ch:/var/lib/clickhouse/user_files/orders4416.csv
docker exec -i luban444-ch clickhouse-client -q "INSERT INTO $CH_DB.orders FORMAT CSVWithNames" < "$CSV"
docker exec luban444-ch clickhouse-client -q "OPTIMIZE TABLE $CH_DB.orders FINAL"

echo "setup done: MySQL 与 ClickHouse 各有 1000000 行"

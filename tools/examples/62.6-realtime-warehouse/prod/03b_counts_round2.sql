-- 03b_counts_round2.sql：第二轮写入后的行数（ODS 9、DWD FINAL 7、ADS 8；ADS 有 1 行旧版本）
USE luban626;

SELECT 'R2. 第二轮写入后的行数' AS step;

SELECT
  (SELECT count() FROM ods_orders)      AS ods_rows,
  (SELECT count() FROM dwd_orders FINAL) AS dwd_final_rows,
  (SELECT count() FROM gmv_1m)          AS ads_rows;

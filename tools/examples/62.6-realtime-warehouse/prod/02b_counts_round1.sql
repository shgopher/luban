-- 02b_counts_round1.sql：第一轮写入后的行数（可重复读出：ODS 6、DWD FINAL 5、ADS 5）
USE luban626;

SELECT 'R1. 第一轮写入后的行数' AS step;

SELECT
  (SELECT count() FROM ods_orders)      AS ods_rows,
  (SELECT count() FROM dwd_orders FINAL) AS dwd_final_rows,
  (SELECT count() FROM gmv_1m)          AS ads_rows;

-- 失败路径二：存储过程 + 动态 SQL
CREATE PROCEDURE load_ads(IN p_dt VARCHAR(10))
BEGIN
  SET @s = CONCAT('INSERT INTO ads.ads_report SELECT * FROM dws.dws_sales WHERE dt = ''', p_dt, '''');
  PREPARE stmt FROM @s;
  EXECUTE stmt;
END;

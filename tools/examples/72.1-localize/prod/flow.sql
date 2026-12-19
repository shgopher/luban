\echo == 1. 地址模板：同一份结构化地址，三个国家三种顺序 ==
SELECT 'DE' AS country, format_address('DE','Hauptstraße','12','10115','Berlin',NULL) AS rendered
UNION ALL SELECT 'US', format_address('US','Market St','1','94103','San Francisco','CA')
UNION ALL SELECT 'JP', format_address('JP','Chiyoda','1-1','100-0001','Chiyoda-ku','Tokyo');

\echo == 2. 姓名顺序：展示按地区，排序键统一「姓 名」==
SELECT 'CN' AS region, * FROM display_name('明','张','CN')
UNION ALL SELECT 'US', * FROM display_name('Ellen','Ripley','US');

\echo == 3. 电话 E.164：去前导 0 + 国家码 + 位数校验 ==
SELECT 'DE' AS region, normalize_phone('DE','030 12345678') AS e164
UNION ALL SELECT 'US', normalize_phone('US','(415) 555-2671')
UNION ALL SELECT 'JP', normalize_phone('JP','03-1234-5678')
UNION ALL SELECT 'CN', normalize_phone('CN','138 0013 8000');

\echo == 4. 失败路径：位数不对、未知地区、未知单位 ==
SELECT normalize_phone('DE','12345');
SELECT normalize_phone('XX','123456789');
SELECT convert_unit(1,'kg','parsec');

\echo == 5. 度量衡：0.5kg 换算为 lb，1 km 换算为 mile ==
SELECT round(500::numeric / 453.59237, 4) AS lb_500g, convert_unit(1,'km','mile') AS mile_per_km;
SELECT round(5.99 / 0.5, 2) AS eur_per_kg, round((5.99 / 0.5) * convert_unit(1,'kg','lb'), 2) AS eur_per_lb;

\echo == 6. 表内容 ==
SELECT country, line_no, template FROM address_template ORDER BY country, line_no;
SELECT region, calling_code, trunk_prefix, nsn_min, nsn_max FROM phone_rule ORDER BY region;

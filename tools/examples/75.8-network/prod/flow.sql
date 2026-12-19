\echo == 0. 种子：需求城市 + 候选仓 + 距离矩阵 + SKU ==
INSERT INTO city VALUES ('上海', 4.0), ('杭州', 2.5), ('南京', 2.0), ('武汉', 1.5), ('成都', 1.2), ('西安', 1.0);
INSERT INTO warehouse VALUES
 ('上海仓', '上海', 25, 12),
 ('杭州仓', '杭州', 25, 6),
 ('武汉仓', '武汉', 25, 5),
 ('成都仓', '成都', 25, 4);
INSERT INTO distance VALUES
 ('上海仓','上海',30),('上海仓','杭州',180),('上海仓','南京',300),('上海仓','武汉',700),('上海仓','成都',1900),('上海仓','西安',1400),
 ('杭州仓','上海',180),('杭州仓','杭州',30),('杭州仓','南京',280),('杭州仓','武汉',650),('杭州仓','成都',1800),('杭州仓','西安',1350),
 ('武汉仓','上海',700),('武汉仓','杭州',650),('武汉仓','南京',500),('武汉仓','武汉',30),('武汉仓','成都',950),('武汉仓','西安',700),
 ('成都仓','上海',1900),('成都仓','杭州',1800),('成都仓','南京',1500),('成都仓','武汉',950),('成都仓','成都',30),('成都仓','西安',700);
INSERT INTO sku VALUES ('SKU-1001', 80);
SELECT sum(orders_wan) AS 总需求_万单每月 FROM city;

\echo == 1. 场景 S1：只留上海仓（12.2 万单 > 仓容 12 万，超容）==
INSERT INTO scenario(scenario_id, name) VALUES ('S1', '单仓-上海');
INSERT INTO scenario_wh VALUES ('S1', '上海仓');
SELECT * FROM evaluate_scenario('S1');
DO $$ BEGIN
  PERFORM activate_scenario('S1');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;

\echo == 2. 场景 S2：上海 + 成都 两仓 ==
INSERT INTO scenario(scenario_id, name) VALUES ('S2', '两仓-上海成都');
INSERT INTO scenario_wh VALUES ('S2', '上海仓'), ('S2', '成都仓');
SELECT * FROM evaluate_scenario('S2');
SELECT city, wh_id, km, (km <= 500) AS 次日达 FROM scenario_assign a JOIN distance d USING (wh_id, city) WHERE a.scenario_id = 'S2' ORDER BY city;
SELECT activate_scenario('S2') AS 生效结果;
SELECT scenario_id, status FROM scenario ORDER BY scenario_id;

\echo == 3. 场景 S3：上海 + 武汉 + 成都 三仓 ==
INSERT INTO scenario(scenario_id, name) VALUES ('S3', '三仓-上海武汉成都');
INSERT INTO scenario_wh VALUES ('S3', '上海仓'), ('S3', '武汉仓'), ('S3', '成都仓');
SELECT * FROM evaluate_scenario('S3');
SELECT city, wh_id, km, (km <= 500) AS 次日达 FROM scenario_assign a JOIN distance d USING (wh_id, city) WHERE a.scenario_id = 'S3' ORDER BY city;
SELECT activate_scenario('S3') AS 生效结果;
SELECT scenario_id, status FROM scenario ORDER BY scenario_id;

\echo == 4. 回切：S3 线上出问题，切回 S2，规则与指标都保留 ==
SELECT rollback_scenario('S2') AS 回切结果;
SELECT scenario_id, status, activated_at IS NOT NULL AS 有生效时间 FROM scenario ORDER BY scenario_id;

\echo == 5. 反例：一个城市被分到两个仓（规则表没有唯一归属）==
INSERT INTO assign_draft VALUES ('D', '上海', '上海仓'), ('D', '上海', '成都仓');
INSERT INTO assign_draft SELECT 'D', city, '上海仓' FROM city WHERE city <> '上海';
SELECT wh_id, round(sum(c.orders_wan), 1) AS 汇总单量_万
  FROM assign_draft a JOIN city c ON c.city = a.city
 WHERE a.scenario_id = 'D' GROUP BY wh_id ORDER BY wh_id;
SELECT round(sum(c.orders_wan), 1) AS 对照_草稿汇总被多算到, (SELECT sum(orders_wan) FROM city) AS 真实需求
  FROM assign_draft a JOIN city c ON c.city = a.city WHERE a.scenario_id = 'D';
DO $$ BEGIN
  INSERT INTO scenario_assign VALUES ('S2', '上海', '成都仓');
EXCEPTION WHEN unique_violation THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;

\echo == 6. 反例：对着正在生效的场景改规则 / 没评估就启用 ==
DO $$ BEGIN
  PERFORM evaluate_scenario('S2');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
INSERT INTO scenario(scenario_id, name) VALUES ('S5', '空草稿');
DO $$ BEGIN
  PERFORM activate_scenario('S5');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;

\echo == 7. 铺货：按覆盖单量备 vs 每仓铺全量（S2 两仓、备 15 天、SKU-1001 单价 80 元）==
SELECT * FROM allocate_stock('S2', 'cover');
SELECT * FROM stock_summary('S2');
SELECT * FROM allocate_stock('S2', 'full');
SELECT * FROM stock_summary('S2');

\echo == 8. 收尾：场景状态与指标总表 ==
SELECT s.scenario_id, s.name, s.status, m.warehouses AS 仓数, m.cover_pct AS 次日达,
       m.rent_wan AS 仓租, m.linehaul_wan AS 干线, m.lastmile_wan AS 末端, m.holding_wan AS 持有,
       m.total_wan AS 合计, m.feasible AS 可行, coalesce(m.note, '') AS 备注
  FROM scenario s LEFT JOIN scenario_metric m USING (scenario_id)
 ORDER BY s.scenario_id;
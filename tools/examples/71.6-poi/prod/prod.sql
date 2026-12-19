-- 71.6 POI 与地址库建设：生产线（PostgreSQL 16）
\pset pager off
\timing off
DROP TABLE IF EXISTS poi_redirect, merge_log, poi_source, poi, category_alias, category, admin_div CASCADE;

CREATE TABLE admin_div (
  code text PRIMARY KEY, name text NOT NULL, level int NOT NULL, parent_code text
);
CREATE TABLE category (
  code text PRIMARY KEY, name text NOT NULL, parent_code text
);
CREATE TABLE category_alias (
  source text NOT NULL, source_cat text NOT NULL, canonical_code text NOT NULL REFERENCES category(code),
  PRIMARY KEY (source, source_cat)
);
CREATE TABLE poi (
  id bigserial PRIMARY KEY, name text NOT NULL, norm_name text NOT NULL,
  category_code text REFERENCES category(code),
  lat double precision NOT NULL, lng double precision NOT NULL,
  phone text, address text,
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'merged', 'closed', 'disabled')),
  updated_at date NOT NULL DEFAULT current_date,
  created_at date NOT NULL DEFAULT current_date,
  CHECK (lat BETWEEN -90 AND 90), CHECK (lng BETWEEN -180 AND 180),
  CHECK (NOT (lat = 0 AND lng = 0))          -- 0,0 是典型脏坐标
);
CREATE TABLE poi_source (
  source text NOT NULL, source_ref text NOT NULL,
  canonical_id bigint NOT NULL REFERENCES poi(id),
  raw_name text, raw_category text, lat double precision, lng double precision,
  phone text, address text, src_updated_at date NOT NULL,
  PRIMARY KEY (source, source_ref)
);
CREATE TABLE merge_log (
  id bigserial PRIMARY KEY, old_id bigint NOT NULL, new_id bigint NOT NULL,
  method text NOT NULL, ts timestamptz DEFAULT now()
);
CREATE TABLE poi_redirect (
  old_id bigint PRIMARY KEY, new_id bigint NOT NULL REFERENCES poi(id)
);

CREATE OR REPLACE FUNCTION dist_m(lat1 float8, lng1 float8, lat2 float8, lng2 float8)
RETURNS float8 LANGUAGE sql IMMUTABLE AS $$
  SELECT 2 * 6371000.0 * asin(sqrt(power(sin(radians(lat2-lat1)/2),2) +
    cos(radians(lat1))*cos(radians(lat2))*power(sin(radians(lng2-lng1)/2),2)));
$$;

-- 名字标准化：全角括号转半角 → 删括号里的分店名 → 去空格 → 小写
CREATE OR REPLACE FUNCTION norm_name(s text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT replace(replace(regexp_replace(translate(lower(trim(s)), '（）', '()'), '\([^)]*\)', '', 'g'), ' ', ''), '　', '');
$$;

-- 一条来源数据进库：版本保护 → 类目映射 → 附近同名/同电话判重 → 挂靠或新建
CREATE OR REPLACE FUNCTION upsert_poi(
  p_source text, p_source_ref text, p_name text, p_cat text,
  p_lat float8, p_lng float8, p_phone text, p_addr text, p_src_ts date)
RETURNS text LANGUAGE plpgsql AS $$
DECLARE
  existing poi_source%ROWTYPE;
  cat text;
  nn text := norm_name(p_name);
  cand bigint;
  new_id bigint;
  upd_cand bigint;
BEGIN
  SELECT * INTO existing FROM poi_source WHERE source = p_source AND source_ref = p_source_ref;
  IF FOUND AND p_src_ts <= existing.src_updated_at THEN
    RETURN format('stale ignored: %s/%s src_ts=%s <= stored %s', p_source, p_source_ref, p_src_ts, existing.src_updated_at);
  END IF;

  SELECT canonical_code INTO cat FROM category_alias WHERE source = p_source AND source_cat = p_cat;

  -- 粗筛：经纬度差值框（等价于 GeoHash 前缀的粗暴版）→ 再算球面距离 ≤ 50m → 同名或同电话
  SELECT p.id INTO cand FROM poi p
   WHERE p.status = 'active'
     AND abs(p.lat - p_lat) < 0.001 AND abs(p.lng - p_lng) < 0.002
     AND dist_m(p.lat, p.lng, p_lat, p_lng) <= 50
     AND (p.norm_name = nn OR (coalesce(p_phone, '') <> '' AND p.phone = p_phone))
   ORDER BY dist_m(p.lat, p.lng, p_lat, p_lng) LIMIT 1;

  IF FOUND AND existing.source IS NOT NULL THEN
    UPDATE poi_source SET canonical_id = cand, raw_name = p_name, raw_category = p_cat,
      lat = p_lat, lng = p_lng, phone = p_phone, address = p_addr, src_updated_at = p_src_ts
      WHERE source = p_source AND source_ref = p_source_ref;
    UPDATE poi SET updated_at = greatest(updated_at, p_src_ts) WHERE id = cand;
    RETURN format('source updated -> POI-%s', cand);
  ELSIF FOUND AND existing.source IS NULL THEN
    INSERT INTO poi_source(source, source_ref, canonical_id, raw_name, raw_category, lat, lng, phone, address, src_updated_at)
      VALUES (p_source, p_source_ref, cand, p_name, p_cat, p_lat, p_lng, p_phone, p_addr, p_src_ts);
    UPDATE poi SET updated_at = greatest(updated_at, p_src_ts) WHERE id = cand;
    RETURN format('attached to POI-%s (same name/phone within 50m)', cand);
  ELSE
    INSERT INTO poi(name, norm_name, category_code, lat, lng, phone, address, updated_at, created_at)
      VALUES (p_name, nn, cat, p_lat, p_lng, p_phone, p_addr, p_src_ts, p_src_ts) RETURNING id INTO new_id;
    INSERT INTO poi_source(source, source_ref, canonical_id, raw_name, raw_category, lat, lng, phone, address, src_updated_at)
      VALUES (p_source, p_source_ref, new_id, p_name, p_cat, p_lat, p_lng, p_phone, p_addr, p_src_ts);
    RETURN format('new POI-%s', new_id);
  END IF;
END $$;

-- 人工合并：来源全部搬到 keep，merge 的 POI 标记 merged 并写 redirect
CREATE OR REPLACE FUNCTION merge_pois(p_keep bigint, p_merge bigint, p_method text)
RETURNS text LANGUAGE plpgsql AS $$
BEGIN
  IF p_keep = p_merge THEN RETURN 'same id, no-op'; END IF;
  IF EXISTS (SELECT 1 FROM poi_redirect WHERE old_id = p_merge) THEN
    RETURN format('POI-%s already merged', p_merge);
  END IF;
  UPDATE poi_source SET canonical_id = p_keep WHERE canonical_id = p_merge;
  UPDATE poi SET status = 'merged' WHERE id = p_merge;
  INSERT INTO poi_redirect(old_id, new_id) VALUES (p_merge, p_keep)
    ON CONFLICT (old_id) DO UPDATE SET new_id = EXCLUDED.new_id;
  INSERT INTO merge_log(old_id, new_id, method) VALUES (p_merge, p_keep, p_method);
  RETURN format('merged POI-%s -> POI-%s (%s)', p_merge, p_keep, p_method);
END $$;

-- 老 id 解析：沿 redirect 最多跳 5 次
CREATE OR REPLACE FUNCTION resolve_poi(p_id bigint) RETURNS bigint LANGUAGE plpgsql AS $$
DECLARE cur bigint := p_id; nxt bigint; i int := 0;
BEGIN
  LOOP
    SELECT new_id INTO nxt FROM poi_redirect WHERE old_id = cur;
    EXIT WHEN nxt IS NULL OR i >= 5;
    cur := nxt; i := i + 1;
  END LOOP;
  RETURN cur;
END $$;

-- 质量体检：重复未并、缺类目、缺地址、过旧、坐标异常
CREATE OR REPLACE FUNCTION quality_check(p_as_of date)
RETURNS TABLE(issue text, poi_id bigint, detail text) LANGUAGE sql STABLE AS $$
  SELECT 'duplicate'::text, a.id, format('与 POI-%s 同名且相距 %.1fm', b.id, dist_m(a.lat,a.lng,b.lat,b.lng))
    FROM poi a JOIN poi b ON a.id < b.id
   WHERE a.status='active' AND b.status='active' AND a.norm_name=b.norm_name
     AND dist_m(a.lat,a.lng,b.lat,b.lng) <= 50
  UNION ALL
  SELECT 'missing_category', id, name FROM poi WHERE status='active' AND category_code IS NULL
  UNION ALL
  SELECT 'missing_address', id, name FROM poi WHERE status='active' AND coalesce(address,'')=''
  UNION ALL
  SELECT 'stale_180d', id, format('%s 更新于 %s', name, updated_at)
    FROM poi WHERE status='active' AND p_as_of - updated_at > 180
  UNION ALL
  SELECT 'bad_coord', id, format('%s,%s', lat, lng)
    FROM poi WHERE status='active' AND (abs(lat) < 0.001 AND abs(lng) < 0.001);
$$;

-- 行政区划解析：按省→市→区县在地址串里找名字
CREATE OR REPLACE FUNCTION parse_admin(addr text)
RETURNS TABLE(province text, city text, district text) LANGUAGE plpgsql STABLE AS $$
DECLARE p text; c text; d text;
BEGIN
  SELECT code INTO p FROM admin_div WHERE level=1 AND position(name IN addr) > 0 ORDER BY length(name) DESC LIMIT 1;
  SELECT code INTO c FROM admin_div WHERE level=2 AND parent_code=p AND position(name IN addr) > 0 ORDER BY length(name) DESC LIMIT 1;
  SELECT code INTO d FROM admin_div WHERE level=3 AND parent_code=c AND position(name IN addr) > 0 ORDER BY length(name) DESC LIMIT 1;
  RETURN QUERY SELECT
    (SELECT name FROM admin_div WHERE code=p),
    (SELECT name FROM admin_div WHERE code=c),
    (SELECT name FROM admin_div WHERE code=d);
END $$;

-- ===== 基础数据 =====
INSERT INTO admin_div VALUES
 ('110000','北京市',1,NULL), ('110105','朝阳区',2,'110000'), ('110105001','建外街道',3,'110105'),
 ('310000','上海市',1,NULL), ('310101','黄浦区',2,'310000'), ('310101001','南京东路街道',3,'310101');
INSERT INTO category VALUES
 ('F001','美食',NULL), ('F00101','面食', 'F001'), ('F00102','饮品', 'F001'),
 ('F0010201','咖啡馆','F00102'), ('F0010202','茶饮','F00102');
INSERT INTO category_alias VALUES
 ('A','美食>面馆','F00101'), ('A','美食>咖啡','F0010201'), ('A','美食>茶饮','F0010202'),
 ('B','餐饮>>面食','F00101'), ('B','餐饮>>饮品','F0010202'), ('C','自报','F0010201')
 ON CONFLICT DO NOTHING;
-- 补一条 A 的来源类目映射，供 r5/r7 使用
INSERT INTO category_alias VALUES ('A','餐饮>咖啡','F0010201') ON CONFLICT DO NOTHING;

\echo '=== 0) 版本 ==='
SELECT version();

\echo '=== 1) 8 条多源 P0I 进库（与原理版同一组数据） ==='
SELECT upsert_poi('A','r1','老张牛肉面(万达店)','美食>面馆',39.996800,116.481050,'13800000001','北京市朝阳区建国路88号','2026-12-01');
SELECT upsert_poi('B','r2','老张牛肉面（万达广场店）','餐饮>>面食',39.996820,116.481080,'13800000001','北京市朝阳区建国路88号','2026-12-01');
SELECT upsert_poi('A','r3','蜜雪冰城(万达店)','美食>茶饮',39.997500,116.482000,'13800000003','北京市朝阳区建国路88号','2026-12-01');
SELECT upsert_poi('B','r4','蜜雪冰城(万达店)','餐饮>>饮品',39.997990,116.482010,NULL,'北京市朝阳区建国路90号','2026-12-01');
SELECT upsert_poi('A','r5','库迪咖啡(万达店)','餐饮>咖啡',39.996900,116.481200,NULL,'北京市朝阳区建国路88号','2026-12-01');
SELECT upsert_poi('C','r6','瑞幸咖啡(万达店)','自报',39.996905,116.481205,NULL,NULL,'2026-12-01');
SELECT upsert_poi('A','r7','星巴克(万达店)','餐饮>咖啡',39.996500,116.480800,'13900000002','北京市朝阳区建国路88号','2026-12-01');
SELECT upsert_poi('C','r8','星巴克(万达广场店)','自报',39.996510,116.480810,'13900000002','北京市朝阳区建国路88号','2026-12-01');

\echo '=== 2) 主 POI 与来源挂靠（应 6 个 active） ==='
SELECT p.id, p.name, p.norm_name, p.category_code, p.status, count(s.*) AS sources
  FROM poi p LEFT JOIN poi_source s ON s.canonical_id = p.id
 GROUP BY p.id ORDER BY p.id;

\echo '=== 3) 失败路径 A：来源重发旧版本 → stale ignored ==='
SELECT upsert_poi('A','r1','老张牛肉面(旧名字)','美食>面馆',39.996800,116.481050,'13800000001',NULL,'2026-11-20');

\echo '=== 4) 英文名变体没自动并：new POI-7，需人工合并 ==='
SELECT upsert_poi('C','r9','COTTI COFFEE(万达广场店)','自报',39.996902,116.481203,NULL,'北京市朝阳区建国路88号','2026-12-10');
SELECT * FROM quality_check('2026-12-19') ORDER BY issue, poi_id;

\echo '=== 5) 人工合并 + 老 id 仍可解析 + 体检重复项归零 ==='
SELECT merge_pois(4, 7, 'same store: Cotti/库迪');
SELECT resolve_poi(7) AS resolve_7, resolve_poi(5) AS resolve_5;
SELECT count(*) AS duplicate_issues_after FROM quality_check('2026-12-19') WHERE issue='duplicate';
SELECT p.id, p.name, count(s.*) AS sources FROM poi p JOIN poi_source s ON s.canonical_id=p.id WHERE p.id=4 GROUP BY p.id;
SELECT old_id, new_id, method FROM merge_log;

\echo '=== 5b) 质量缺口样例：未知类目+过旧 POI（来源 D） ==='
SELECT upsert_poi('D','d1','无名小店','其它',39.996100,116.480100,NULL,'北京市朝阳区建国路88号','2026-01-01');

\echo '=== 6) 失败路径 B：脏坐标 (0,0) 被 CHECK 拒绝 ==='
DO $$ BEGIN
  INSERT INTO poi(name,norm_name,lat,lng) VALUES ('脏数据','脏数据',0,0);
EXCEPTION WHEN check_violation THEN
  RAISE NOTICE 'rejected: %', SQLERRM;
END $$;

\echo '=== 7) 地址库：行政区划解析 3 个地址 ==='
SELECT a.addr, x.* FROM (VALUES
  ('北京市朝阳区建国路88号'), ('北京市朝阳区建外街道建国路88号'), ('上海市黄浦区南京东路100号')
) AS a(addr), LATERAL parse_admin(a.addr) x;

\echo '=== 8) 质量体检总览（2026-12-19） ==='
SELECT issue, count(*) FROM quality_check('2026-12-19') GROUP BY issue ORDER BY issue;

\echo '=== 9) 可退：单条 POI 下线（disabled）不进服务侧查询 ==='
UPDATE poi SET status='disabled' WHERE id=6;
SELECT count(*) AS active_pois FROM poi WHERE status='active';
UPDATE poi SET status='active' WHERE id=6;
SELECT count(*) AS active_pois_after_rollback FROM poi WHERE status='active';
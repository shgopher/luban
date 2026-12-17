-- 59.5 生产版：状态迁移存 PostgreSQL 16，口径写在视图里
DROP VIEW IF EXISTS v_report;
DROP VIEW IF EXISTS v_req;
DROP VIEW IF EXISTS v_interval;
DROP TABLE IF EXISTS transitions;

CREATE TABLE transitions (
    id         text        NOT NULL,
    ts         timestamptz NOT NULL,
    from_state text        NOT NULL,
    to_state   text        NOT NULL,
    source     text        NOT NULL
);

-- \copy 是 psql 客户端命令：读的是 psql 所在容器里看到的 /work/data/transitions.csv
\copy transitions (id, ts, from_state, to_state, source) FROM '/work/data/transitions.csv' WITH (FORMAT csv, HEADER true)

-- 每个状态区间一行：从这次迁移的 ts 到下一次迁移的 ts；按「迁入状态」归为 vat / wait
CREATE VIEW v_interval AS
SELECT id, from_state, to_state, ts,
       lead(ts) OVER (PARTITION BY id ORDER BY ts) AS next_ts,
       CASE WHEN to_state IN ('分析','开发中','评审中','测试中') THEN 'vat' ELSE 'wait' END AS kind
FROM transitions;

-- 每个需求一行：前置时间（天）、增值小时、等待小时、是否被打回
CREATE VIEW v_req AS
SELECT id,
       extract(epoch FROM (max(ts) - min(ts))) / 86400.0 AS lt_days,
       sum(extract(epoch FROM (next_ts - ts)) / 3600.0) FILTER (WHERE kind = 'vat') AS vat_h,
       sum(extract(epoch FROM (next_ts - ts)) / 3600.0) FILTER (WHERE kind = 'wait') AS wait_h,
       bool_or(from_state = '测试中' AND to_state = '开发中') AS reworked
FROM v_interval
GROUP BY id;

-- 汇总一行：改口径只改 v_interval 里的 CASE，下游视图和报表自动跟着变
CREATE VIEW v_report AS
SELECT count(*) AS reqs,
       round(percentile_cont(0.5) WITHIN GROUP (ORDER BY lt_days)::numeric, 1) AS p50_days,
       round(percentile_cont(0.85) WITHIN GROUP (ORDER BY lt_days)::numeric, 1) AS p85_days,
       round(avg(lt_days)::numeric, 1) AS mean_days,
       round(max(lt_days)::numeric, 1) AS max_days,
       round(sum(lt_days)::numeric, 1) AS total_days,
       round(coalesce(sum(vat_h), 0)) AS vat_h,
       round(coalesce(sum(wait_h), 0)) AS wait_h,
       round(sum(lt_days) * 24) AS total_h,
       round(100 * sum(vat_h) / (sum(lt_days) * 24), 1) AS flow_eff_pct,
       round(100 - 100 * sum(vat_h) / (sum(lt_days) * 24), 1) AS wait_pct,
       count(*) FILTER (WHERE reworked) AS reworked,
       round(100.0 * count(*) FILTER (WHERE reworked) / count(*)) AS ca_pct
FROM v_req;
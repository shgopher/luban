-- 固定时钟表：把“系统当前时间”钉死在 2026-12-18 12:00（东八区），
-- 这样每次复现的耗时、告警小时数完全一致；真实系统直接用 now()。
CREATE TABLE clock (
  as_of timestamptz NOT NULL
);

INSERT INTO clock (as_of) VALUES ('2026-12-18 12:00:00+08');

-- 历史分段耗时：每段 10 个历史样本（与原理版同一组数据）
CREATE TABLE segment_history (
  segment text NOT NULL,
  seq     int  NOT NULL,
  hours   numeric NOT NULL,
  PRIMARY KEY (segment, seq)
);

INSERT INTO segment_history (segment, seq, hours) VALUES
  ('pick',1,4),('pick',2,5),('pick',3,5),('pick',4,6),('pick',5,6),
  ('pick',6,7),('pick',7,7),('pick',8,8),('pick',9,9),('pick',10,10),
  ('line',1,20),('line',2,22),('line',3,24),('line',4,26),('line',5,28),
  ('line',6,30),('line',7,32),('line',8,34),('line',9,36),('line',10,40),
  ('hub',1,8),('hub',2,9),('hub',3,10),('hub',4,11),('hub',5,12),
  ('hub',6,13),('hub',7,14),('hub',8,15),('hub',9,16),('hub',10,18),
  ('last',1,12),('last',2,14),('last',3,16),('last',4,18),('last',5,20),
  ('last',6,22),('last',7,24),('last',8,26),('last',9,28),('last',10,30);

-- 运单主表：一票货一行
CREATE TABLE waybill (
  waybill_no     text PRIMARY KEY,
  created_at     timestamptz NOT NULL,
  origin         text NOT NULL,
  dest           text NOT NULL,
  carrier        text NOT NULL,
  promised_hours int NOT NULL DEFAULT 96
);

-- 轨迹事件表：一次扫描一行；voided 用于“错扫作废”而不是物理删除
CREATE TABLE track_event (
  event_id    bigserial PRIMARY KEY,
  waybill_no  text NOT NULL REFERENCES waybill(waybill_no),
  event_type  text NOT NULL CHECK (event_type IN ('揽收','发车','到分拨','派送','签收','异常')),
  occurred_at timestamptz NOT NULL,
  location    text,
  voided      boolean NOT NULL DEFAULT false
);

-- ETA 当前快照：一票一行，重算时先删后写（同一事务里，幂等）
CREATE TABLE eta_current (
  waybill_no text PRIMARY KEY REFERENCES waybill(waybill_no),
  eta_hours  numeric NOT NULL CHECK (eta_hours > 0),
  basis      text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- 视图：按事件发生时间（不是 event_id）计算每票的当前状态和 ETA。
-- 已发生段用实际耗时替换，剩余段用历史 P50（percentile_cont 0.5）。
CREATE OR REPLACE VIEW v_waybill_eta AS
WITH p AS (
  SELECT
    percentile_cont(0.5) WITHIN GROUP (ORDER BY hours) FILTER (WHERE segment = 'pick') AS p_pick,
    percentile_cont(0.5) WITHIN GROUP (ORDER BY hours) FILTER (WHERE segment = 'line') AS p_line,
    percentile_cont(0.5) WITHIN GROUP (ORDER BY hours) FILTER (WHERE segment = 'hub')  AS p_hub,
    percentile_cont(0.5) WITHIN GROUP (ORDER BY hours) FILTER (WHERE segment = 'last') AS p_last
  FROM segment_history
),
m AS (
  SELECT w.waybill_no, w.created_at, w.promised_hours,
         MIN(e.occurred_at) FILTER (WHERE e.event_type = '揽收')   AS t_pick,
         MIN(e.occurred_at) FILTER (WHERE e.event_type = '到分拨') AS t_hub,
         MIN(e.occurred_at) FILTER (WHERE e.event_type = '派送')   AS t_deliver,
         MIN(e.occurred_at) FILTER (WHERE e.event_type = '签收')   AS t_sign,
         MAX(e.occurred_at) FILTER (WHERE NOT e.voided)             AS last_scan_at
  FROM waybill w
  LEFT JOIN track_event e ON e.waybill_no = w.waybill_no AND NOT e.voided
  GROUP BY w.waybill_no, w.created_at, w.promised_hours
)
SELECT m.waybill_no,
       m.last_scan_at,
       CASE
         WHEN m.t_sign IS NOT NULL THEN EXTRACT(EPOCH FROM (m.t_sign - m.created_at)) / 3600
         ELSE COALESCE(EXTRACT(EPOCH FROM (m.t_pick - m.created_at)) / 3600, p.p_pick)
            + COALESCE(EXTRACT(EPOCH FROM (m.t_hub - m.t_pick)) / 3600, p.p_line)
            + COALESCE(EXTRACT(EPOCH FROM (m.t_deliver - m.t_hub)) / 3600, p.p_hub)
            + COALESCE(EXTRACT(EPOCH FROM (m.t_sign - m.t_deliver)) / 3600, p.p_last)
       END::numeric AS eta_hours,
       CASE
         WHEN m.t_sign IS NOT NULL THEN 'signed'
         WHEN m.t_deliver IS NOT NULL THEN 'out_for_delivery'
         WHEN m.t_hub IS NOT NULL THEN 'at_hub'
         WHEN m.t_pick IS NOT NULL THEN 'picked'
         ELSE 'created'
       END AS basis
FROM m CROSS JOIN p;
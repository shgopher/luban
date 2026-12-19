-- 05_reconcile.sql：离线从 ODS 原始事件重算，与实时 ADS 逐窗口对比
USE luban626;

SELECT 'E. 批处理重算（从 ODS 按业务主键取最大版本，再按窗口+区域求和）' AS step;
SELECT count() AS batch_windows, sum(gross) AS gross, sum(refund) AS refund, sum(net) AS net
FROM (
  SELECT
    toDateTime('2026-11-19 00:00:00') + toIntervalSecond(intDiv(event_time, 60) * 60) AS window_start,
    region,
    sum(amount) AS gross,
    toInt64(sumIf(amount, status = 'refunded')) AS refund,
    toInt64(sum(amount)) - toInt64(sumIf(amount, status = 'refunded')) AS net
  FROM (
    SELECT o.id AS id, d.region AS region, o.amount AS amount,
           o.status AS status, o.event_time AS event_time, o.version AS version
    FROM ods_orders AS o
    INNER JOIN dim_user AS d ON d.user_id = o.user_id
    ORDER BY o.version DESC
    LIMIT 1 BY id
  )
  GROUP BY window_start, region
);

SELECT 'F. 实时 vs 批处理逐窗口差异（应为 0 行）' AS step;
SELECT b.window_start, b.region,
       b.gross AS batch_gross, r.gross AS rt_gross,
       b.refund AS batch_refund, r.refund AS rt_refund,
       b.net AS batch_net, r.net AS rt_net
FROM (
  SELECT
    toDateTime('2026-11-19 00:00:00') + toIntervalSecond(intDiv(event_time, 60) * 60) AS window_start,
    region,
    sum(amount) AS gross,
    toInt64(sumIf(amount, status = 'refunded')) AS refund,
    toInt64(sum(amount)) - toInt64(sumIf(amount, status = 'refunded')) AS net
  FROM (
    SELECT o.id AS id, d.region AS region, o.amount AS amount,
           o.status AS status, o.event_time AS event_time, o.version AS version
    FROM ods_orders AS o
    INNER JOIN dim_user AS d ON d.user_id = o.user_id
    ORDER BY o.version DESC
    LIMIT 1 BY id
  )
  GROUP BY window_start, region
) AS b
FULL OUTER JOIN (
  SELECT window_start, region,
         argMax(gross, version)  AS gross,
         argMax(refund, version) AS refund,
         argMax(net, version)    AS net
  FROM gmv_1m
  GROUP BY window_start, region
) AS r USING (window_start, region)
WHERE b.gross IS NULL OR r.gross IS NULL
   OR b.gross != r.gross OR b.refund != r.refund OR b.net != r.net;

SELECT 'G. 差异窗口数（0 表示对账一致）' AS step;
SELECT count() AS diff_windows
FROM (
  SELECT b.window_start, b.region
  FROM (
    SELECT
      toDateTime('2026-11-19 00:00:00') + toIntervalSecond(intDiv(event_time, 60) * 60) AS window_start,
      region,
      sum(amount) AS gross,
      toInt64(sumIf(amount, status = 'refunded')) AS refund,
      toInt64(sum(amount)) - toInt64(sumIf(amount, status = 'refunded')) AS net
    FROM (
      SELECT o.id AS id, d.region AS region, o.amount AS amount,
             o.status AS status, o.event_time AS event_time, o.version AS version
      FROM ods_orders AS o
      INNER JOIN dim_user AS d ON d.user_id = o.user_id
      ORDER BY o.version DESC
      LIMIT 1 BY id
    )
    GROUP BY window_start, region
  ) AS b
  FULL OUTER JOIN (
    SELECT window_start, region,
           argMax(gross, version)  AS gross,
           argMax(refund, version) AS refund,
           argMax(net, version)    AS net
    FROM gmv_1m
    GROUP BY window_start, region
  ) AS r USING (window_start, region)
  WHERE b.gross IS NULL OR r.gross IS NULL
     OR b.gross != r.gross OR b.refund != r.refund OR b.net != r.net
);

-- 错误写法：t7 到达后直接 UPSERT，不删掉 conv2 原来的渠道行
INSERT INTO attribution_line (conv_id, model, channel, credit_cents)
SELECT conv_id, 'last-click', channel, value_cents
FROM (
  SELECT DISTINCT ON (c.conv_id)
         c.conv_id,
         c.value_cents,
         t.channel
  FROM conversion c
  JOIN touchpoint t
    ON t.device_id = c.device_id
   AND t.clicked_at >= c.converted_at - interval '168 hours'
   AND t.clicked_at <= c.converted_at
  ORDER BY c.conv_id, t.clicked_at DESC, t.click_id DESC
) picked
ON CONFLICT (conv_id, model, channel)
DO UPDATE SET credit_cents = EXCLUDED.credit_cents,
              calculated_at = now();

SELECT c.conv_id,
       c.value_cents,
       count(a.*) AS ledger_rows,
       coalesce(sum(a.credit_cents), 0) AS credited_cents
FROM conversion c
LEFT JOIN attribution_line a
  ON a.conv_id = c.conv_id
 AND a.model = 'last-click'
WHERE c.conv_id = 'conv2'
GROUP BY c.conv_id, c.value_cents;
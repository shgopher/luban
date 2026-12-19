BEGIN;

DELETE FROM attribution_line WHERE model = 'last-click';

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

COMMIT;

SELECT conv_id, model, channel, credit_cents
FROM attribution_line
ORDER BY conv_id, channel;
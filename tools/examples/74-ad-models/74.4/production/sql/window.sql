SELECT c.conv_id,
       count(t.click_id) FILTER (
         WHERE t.clicked_at >= c.converted_at - interval '168 hours'
       ) AS clicks_168h,
       count(t.click_id) FILTER (
         WHERE t.clicked_at >= c.converted_at - interval '720 hours'
       ) AS clicks_720h
FROM conversion c
LEFT JOIN touchpoint t
  ON t.device_id = c.device_id
 AND t.clicked_at <= c.converted_at
GROUP BY c.conv_id
ORDER BY c.conv_id;
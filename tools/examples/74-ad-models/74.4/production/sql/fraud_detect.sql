SELECT device_id,
       count(*) AS clicks,
       count(*) FILTER (WHERE ctit_sec < 3) AS fast_installs,
       sum(cost_cents) AS billed_cents
FROM click_charge
WHERE status = 'billed'
GROUP BY device_id
HAVING count(*) > 20
    OR count(*) FILTER (WHERE ctit_sec < 3) > 10
ORDER BY clicks DESC;
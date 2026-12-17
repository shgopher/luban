-- 季度排期：按分数从高到低，预算 40 人日；装得下的排进本季度，装不下的留下季度。
WITH ranked AS (
  SELECT id, title, principal, interest, exposure, age_months,
         ROUND(interest * exposure * (1 + age_months / 24.0) / principal, 2) AS score
  FROM v_debt
  WHERE status = 'open'
),
plan AS (
  SELECT *,
         SUM(principal) OVER (ORDER BY score DESC, id) AS spent_if_funded
  FROM ranked
)
SELECT id, title, principal, interest, exposure, age_months, score,
       CASE WHEN spent_if_funded <= 40 THEN '本季度还' ELSE '下季度再做' END AS decision
FROM plan
ORDER BY score DESC, id;
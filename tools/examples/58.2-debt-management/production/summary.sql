-- 预算汇总：本季度花多少本金、少损失多少利息、几个月回本。
WITH ranked AS (
  SELECT id, principal, interest, exposure, age_months,
         interest * exposure * (1 + age_months / 24.0) / principal AS score
  FROM v_debt
  WHERE status = 'open'
),
plan AS (
  SELECT *,
         SUM(principal) OVER (ORDER BY score DESC, id) AS spent_if_funded
  FROM ranked
)
SELECT CAST(SUM(CASE WHEN spent_if_funded <= 40 THEN principal END) AS INT)             AS spent,
       ROUND(SUM(CASE WHEN spent_if_funded <= 40 THEN interest * 3 END), 1)             AS saved_quarter,
       ROUND(SUM(CASE WHEN spent_if_funded <= 40 THEN principal END)
             / SUM(CASE WHEN spent_if_funded <= 40 THEN interest END), 1)               AS payback_months
FROM plan;
SELECT COUNT(DISTINCT phase)                     AS phases,
       MAX(phase_weeks)                          AS max_phase_weeks,
       (SELECT COUNT(*) FROM refactors WHERE status = 'planned' AND impact >= 2) AS kept_rows,
       (SELECT COUNT(*) FROM refactors WHERE status = 'planned' AND impact < 2)  AS dropped_rows
FROM v_plan;
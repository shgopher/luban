SELECT '每阶段有截止日' AS check_name,
       CASE WHEN COUNT(*) = 0 THEN 'OK'
            ELSE 'FAIL：' || COUNT(*) || ' 条缺截止日' END AS result
FROM v_plan WHERE deadline IS NULL OR deadline NOT LIKE '____-__-__'
UNION ALL
SELECT '每阶段 ≤ 12 周',
       CASE WHEN COUNT(*) = 0 THEN 'OK'
            ELSE 'FAIL：阶段 ' || group_concat(phase) || ' 超过 12 周' END
FROM (SELECT phase FROM v_plan GROUP BY phase HAVING SUM(weeks) > 12)
UNION ALL
SELECT '每条有 owner',
       CASE WHEN COUNT(*) = 0 THEN 'OK'
            ELSE 'FAIL：' || COUNT(*) || ' 条没 owner' END
FROM v_plan WHERE owner IS NULL OR length(owner) = 0
UNION ALL
SELECT '每阶段有可量化收益',
       CASE WHEN COUNT(*) = 0 THEN 'OK'
            ELSE 'FAIL：' || COUNT(*) || ' 条没写收益' END
FROM v_plan WHERE benefit IS NULL OR length(benefit) = 0;
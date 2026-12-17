-- 质检②：抓「漏记打回」——测试中一口气超过 24 小时，且没有一条「开发中→测试中」的复测迁移
SELECT '质检② 「测试中」单段停留 > 24 小时的需求：' || count(*) || ' 个'
FROM v_interval WHERE to_state = '测试中' AND extract(epoch FROM (next_ts - ts)) / 3600 > 24;
SELECT '质检② 「开发中 → 测试中」复测迁移：' || count(*) || ' 条'
FROM transitions WHERE from_state = '开发中' AND to_state = '测试中';
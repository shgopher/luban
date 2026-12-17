-- 质检①：抓「批量拖拽」——所有需求的总时长都不到 30 分钟，且来源全是 manual
SELECT '质检① 总时长 < 30 分钟的需求：' || count(*) || ' 个' FROM v_req WHERE lt_days * 1440 < 30;
SELECT '质检① source = manual 的迁移：' || count(*) || ' 条' FROM transitions WHERE source = 'manual';
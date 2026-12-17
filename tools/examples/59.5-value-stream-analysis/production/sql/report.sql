-- 输出的四行与原理版 Go 的打印逐字对应，方便两层对拍
SELECT '需求 ' || reqs || ' 个；前置时间（天）：P50 ' || p50_days || '  P85 ' || p85_days
       || '  均值 ' || mean_days || '  最长 ' || max_days FROM v_report;
SELECT '汇总：增值 ' || vat_h || 'h，等待 ' || wait_h || 'h，合计 ' || total_h || 'h（' || total_days || ' 天）' FROM v_report;
SELECT '流动效率 = 增值 / 总时长 = ' || flow_eff_pct || '%；等待占 ' || wait_pct || '%' FROM v_report;
SELECT '%C/A（被打回比例）= ' || reworked || '/' || reqs || ' = ' || ca_pct || '%' FROM v_report;
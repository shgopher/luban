-- 4.8 生产版：对 scorecard.csv 做门槛淘汰 + 加权打分 + 敏感性检验。
-- 只读查询，不建表、不写文件；关掉终端即撤销。
-- 用法：duckdb -csv -c ".read eval.sql"（在 scorecard.csv 所在目录）

.mode box
.print '== 原始评分卡 =='
SELECT * FROM read_csv_auto('scorecard.csv', header=true) ORDER BY vendor;

.print ''
.print '== 第一步：硬门槛淘汰 =='
-- 门槛是布尔证据（DuckDB 把 CSV 里的 yes/no 读成布尔真/假），四项全过才进入打分；缺任一项直接淘汰。
CREATE VIEW gate_pass AS
SELECT vendor, func, stability, compliance, cost, service
FROM read_csv_auto('scorecard.csv', header=true)
WHERE cert AND sla>=99.90 AND exportable AND finance;

SELECT vendor FROM gate_pass ORDER BY vendor;
.print '被淘汰的（对照）：'
SELECT vendor FROM read_csv_auto('scorecard.csv', header=true)
WHERE NOT (cert AND sla>=99.90 AND exportable AND finance)
ORDER BY vendor;

.print ''
.print '== 第二步：默认权重加权打分 =='
-- 加权分 = Σ(维度×权重)；ROUND(...,2) 与原理版保持两位小数对拍。
SELECT vendor,
       ROUND(func*0.30 + stability*0.25 + compliance*0.20 + cost*0.15 + service*0.10, 2) AS score
FROM gate_pass
ORDER BY score DESC;

.print ''
.print '== 第三步：敏感性检验——三套权重下的冠军 =='
-- 把权重当参数换，观察冠军是否易主。
WITH s(vendor, score, w) AS (
  SELECT vendor, ROUND(func*0.30+stability*0.25+compliance*0.20+cost*0.15+service*0.10,2), '默认' FROM gate_pass
  UNION ALL
  SELECT vendor, ROUND(func*0.15+stability*0.25+compliance*0.25+cost*0.25+service*0.10,2), '合规成本加重' FROM gate_pass
  UNION ALL
  SELECT vendor, ROUND(func*0.50+stability*0.15+compliance*0.10+cost*0.15+service*0.10,2), '功能主导' FROM gate_pass
)
SELECT w AS 权重方案, arg_max(vendor, score) AS 冠军, MAX(score) AS 冠军分
FROM s GROUP BY w;

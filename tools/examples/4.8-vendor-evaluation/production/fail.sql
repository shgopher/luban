-- 4.8 生产版：真实失败路径。只读，不改数据；每个会话自建视图，不依赖上一个会话。
CREATE VIEW gate_pass AS
SELECT vendor, func, stability, compliance, cost, service
FROM read_csv_auto('scorecard.csv', header=true)
WHERE cert AND sla>=99.90 AND exportable AND finance;

-- 失败路径一：忘了过门槛就把 D 计分——无资质却拿最高分，示范「门槛折算成分数」的后果。
.print '== 失败路径一：不过门槛直接打分（D 无资质却最高分） =='
SELECT vendor,
       ROUND(func*0.30 + stability*0.25 + compliance*0.20 + cost*0.15 + service*0.10, 2) AS score
FROM read_csv_auto('scorecard.csv', header=true)
ORDER BY score DESC;

-- 失败路径二：权重和写成 1 却漏了一项（服务权重写成 0），分数被系统性压低、排名可能失真。
.print ''
.print '== 失败路径二：权重漏项（服务=0，和≠1） =='
SELECT vendor,
       ROUND(func*0.30 + stability*0.25 + compliance*0.20 + cost*0.15 + service*0.00, 2) AS score
FROM gate_pass
ORDER BY score DESC;

-- 失败路径三：列名拼错，DuckDB 真实报 Binder Error（见 raw 回显）。
.print ''
.print '== 失败路径三：列名拼写错误（stabilty） =='
SELECT vendor, stabilty FROM read_csv_auto('scorecard.csv', header=true);

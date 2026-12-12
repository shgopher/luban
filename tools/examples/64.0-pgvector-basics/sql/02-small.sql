-- 连 + 验（小表）：和原理版完全相同的 6 条、3 维向量。
-- 先用 3 维，是为了让 Go 算出的 cos 和 SQL 算出的 cos 能逐行对上。
DROP TABLE IF EXISTS docs_small;
CREATE TABLE docs_small (
    id   int PRIMARY KEY,
    text text NOT NULL,
    emb  vector(3) NOT NULL
);

INSERT INTO docs_small (id, text, emb) VALUES
  (1, '手机电池不耐用，想买个充电宝', '[0.9,0.1,0.3]'),
  (2, '65W 快充充电器',               '[0.8,0.1,0.4]'),
  (3, '双人露营帐篷',                 '[0.1,0.9,0.3]'),
  (4, '户外防晒衣',                   '[0.1,0.8,0.25]'),
  (5, '咖啡豆 中度烘焙',              '[0,0.1,0.9]'),
  (6, '婴儿纸尿裤 大包装',            '[0,0.2,0.7]');

-- <=> 是「余弦距离」= 1 - 余弦相似度；按它升序排，就是按相似度从高到低。
-- 1 - (emb <=> 查询) 换回大家熟悉的相似度，方便和 Go 的输出对照。
SELECT id,
       round((1 - (emb <=> '[0.85,0.15,0.2]'))::numeric, 4) AS cos,
       text
FROM docs_small
ORDER BY emb <=> '[0.85,0.15,0.2]'
LIMIT 3;

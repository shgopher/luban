-- 大表：768 维。先只建表，索引等数据灌完再建（原因见 README 的「顺序坑」）。
DROP TABLE IF EXISTS docs_big;
CREATE TABLE docs_big (
    id    bigserial PRIMARY KEY,
    text  text NOT NULL,
    cat   text,
    price int,
    emb   vector(768) NOT NULL
);

-- 评测用的查询单独存一张表：真实项目里查询集是一份固定资产，
-- 换索引、换参数都在同一批查询上比，否则数字没法对比。
DROP TABLE IF EXISTS queries;
CREATE TABLE queries (
    id   int PRIMARY KEY,
    text text NOT NULL,
    emb  vector(768) NOT NULL
);

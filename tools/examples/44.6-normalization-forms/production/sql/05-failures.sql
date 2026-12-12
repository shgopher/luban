-- 失败路径：原文留下的“合法 DDL”其实不合法，MySQL 8.0.46 真实报错
-- 原文写法：user_id PK、裸列名、没有类型 —— 三条各报一次

-- 失败 1：PK 不是合法列类型/约束写法
CREATE TABLE users_bad (user_id PK, name, city);

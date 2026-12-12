-- 44.0 第二段：建一个应用程序专用的账号，只授权 shop 这一个库
-- 用法：docker exec -i mysql44 mysql -uroot -pLab44Root --table < sql/02-appuser.sql
-- 应用连数据库不该用 root；这一步模拟生产上的最小授权。

CREATE USER 'lab'@'%' IDENTIFIED BY 'Lab44mysql';
GRANT ALL PRIVILEGES ON shop.* TO 'lab'@'%';

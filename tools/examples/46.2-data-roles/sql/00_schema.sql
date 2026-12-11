-- 46.2 数据角色：主数据（orders）+ 派生数据（dws_order_daily）+ 备份账本
-- 主数据只有一张业务表；派生表全部可丢弃重算；账本单独一个库（关键，见 README）。

DROP DATABASE IF EXISTS shop;
CREATE DATABASE shop DEFAULT CHARACTER SET utf8mb4;

CREATE TABLE shop.orders (
  id         BIGINT        NOT NULL,
  user_id    BIGINT        NOT NULL,
  status     TINYINT       NOT NULL COMMENT '1=已下单 2=已支付 9=已取消',
  amount     DECIMAL(10,2) NOT NULL,
  created_at DATETIME      NOT NULL,
  PRIMARY KEY (id),
  KEY idx_created (created_at)
) ENGINE=InnoDB COMMENT='主数据：唯一可写的地方';

-- 派生层：从 orders 聚合而来，随时可以 DROP 后重算
CREATE TABLE shop.dws_order_daily (
  d            DATE          NOT NULL,
  orders_cnt   INT           NOT NULL,
  paid_amt     DECIMAL(12,2) NOT NULL,
  canceled_cnt INT           NOT NULL,
  built_at     DATETIME      NOT NULL,
  PRIMARY KEY (d)
) ENGINE=InnoDB COMMENT='派生数据：丢了重算，不许被业务直接写';

-- 账本放在另一个库：恢复 shop 时它不会被一起回滚。
-- 这条不是洁癖——账本若和业务同库，一次“恢复到备份点”会把“我这个备份是好的”这条记录一起抹掉。
CREATE DATABASE IF NOT EXISTS ops_meta DEFAULT CHARACTER SET utf8mb4;
DROP TABLE IF EXISTS ops_meta.backup_ledger;
CREATE TABLE ops_meta.backup_ledger (
  id          INT AUTO_INCREMENT PRIMARY KEY,
  taken_at    DATETIME     NOT NULL,
  method      VARCHAR(64)  NOT NULL,
  binlog_file VARCHAR(64)  NULL,
  binlog_pos  BIGINT       NULL,
  size_bytes  BIGINT       NULL,
  verified    TINYINT      NOT NULL DEFAULT 0 COMMENT '0=没验过 1=在影子库导入并核对过'
) ENGINE=InnoDB COMMENT='运维元数据，不是业务数据';

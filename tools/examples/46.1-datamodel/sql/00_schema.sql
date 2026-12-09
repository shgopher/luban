-- 46.1 数据建模：星型模型 + 缓慢变化维（SCD-2）的实验库
-- 目标：用真实 MySQL 跑通「贴源变更日志 → 维度版本链 → 事实锁定代理键 → 两种口径查询」。

DROP DATABASE IF EXISTS dw;
CREATE DATABASE dw DEFAULT CHARACTER SET utf8mb4;
USE dw;

-- 1) 贴源变更日志：只增不改。上游 ERP 每变一次商品属性，就多一条带生效日的记录。
CREATE TABLE stg_product_change (
  product_id     VARCHAR(16) NOT NULL,
  name           VARCHAR(64) NOT NULL,
  category       VARCHAR(32) NOT NULL,
  effective_date DATE        NOT NULL COMMENT '属性从这一天起生效（业务时间，不是入库时间）',
  batch_id       VARCHAR(32) NOT NULL,
  loaded_at      DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (product_id, effective_date)
) ENGINE=InnoDB;

-- 2) 维度表：SCD-2。一个业务键多行，每行一段生效区间。
CREATE TABLE dim_product (
  product_key BIGINT UNSIGNED NOT NULL COMMENT '代理键 = hash(product_id, valid_from)，可重算、可稳定复现',
  product_id  VARCHAR(16) NOT NULL COMMENT '业务键（ERP 里的商品编码）',
  name        VARCHAR(64) NOT NULL,
  category    VARCHAR(32) NOT NULL,
  valid_from  DATE        NOT NULL,
  valid_to    DATE        NOT NULL COMMENT '9999-12-31 表示当前版本',
  is_current  TINYINT(1)  NOT NULL,
  version     INT         NOT NULL,
  PRIMARY KEY (product_key),
  KEY idx_asof (product_id, valid_from, valid_to),
  KEY idx_current (product_id, is_current)
) ENGINE=InnoDB;

-- 3) 事实表：只存代理键，不存业务键、不存类目名。
CREATE TABLE fact_sales (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  order_no    VARCHAR(32) NOT NULL,
  product_key BIGINT UNSIGNED NOT NULL,
  sale_date   DATE NOT NULL,
  amount      DECIMAL(12,2) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_order (order_no, sale_date),
  KEY idx_product (product_key)
) ENGINE=InnoDB;

-- 4) 贴源事实：来自订单库的明细，带业务键和业务日期。
CREATE TABLE stg_sales (
  order_no   VARCHAR(32) NOT NULL,
  product_id VARCHAR(16) NOT NULL,
  sale_date  DATE NOT NULL,
  amount     DECIMAL(12,2) NOT NULL,
  PRIMARY KEY (order_no, sale_date)
) ENGINE=InnoDB;

-- 5) 反面教材：用 SCD-1（原地覆盖）建的维度，演示“历史被改写”。
CREATE TABLE dim_product_scd1 (
  product_id VARCHAR(16) NOT NULL,
  name       VARCHAR(64) NOT NULL,
  category   VARCHAR(32) NOT NULL,
  PRIMARY KEY (product_id)
) ENGINE=InnoDB;

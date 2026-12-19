-- 67.3 生产版：两张事实源表 + 挂账池 + 运行记录（MySQL 8.4.3）
CREATE TABLE IF NOT EXISTS ledger (
  trade_no   VARCHAR(32) NOT NULL,
  status     VARCHAR(16) NOT NULL,
  amt_cents  BIGINT      NOT NULL COMMENT '金额，单位：分',
  biz_date   DATE        NOT NULL COMMENT '平台记账日期',
  PRIMARY KEY (trade_no),
  KEY idx_biz_date (biz_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='平台账';

CREATE TABLE IF NOT EXISTS channel_bill (
  trade_no   VARCHAR(32) NOT NULL,
  status     VARCHAR(16) NOT NULL,
  amt_cents  BIGINT      NOT NULL COMMENT '金额，单位：分',
  bill_date  DATE        NOT NULL COMMENT '渠道账单日期',
  paid_at    DATETIME    NOT NULL COMMENT '渠道支付完成时间',
  PRIMARY KEY (trade_no),
  KEY idx_bill_date (bill_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='渠道账单：trade_no 做主键，重复投递靠主键挡住';

CREATE TABLE IF NOT EXISTS recon_diff (
  id          BIGINT       NOT NULL AUTO_INCREMENT,
  trade_no    VARCHAR(32)  NOT NULL,
  diff_type   VARCHAR(32)  NOT NULL,
  detail      VARCHAR(255) NOT NULL,
  action      VARCHAR(128) NOT NULL,
  status      VARCHAR(16)  NOT NULL DEFAULT 'OPEN',
  first_seen  DATE         NOT NULL,
  last_seen   DATE         NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_trade_type (trade_no, diff_type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='挂账池：同一笔同一类型只有一条';

CREATE TABLE IF NOT EXISTS recon_run (
  id            BIGINT   NOT NULL AUTO_INCREMENT,
  window_date   DATE     NOT NULL,
  matched_cnt   INT      NOT NULL,
  long_cnt      INT      NOT NULL,
  short_cnt     INT      NOT NULL,
  amt_cnt       INT      NOT NULL,
  status_cnt    INT      NOT NULL,
  time_diff_cnt INT      NOT NULL,
  new_cnt       INT      NOT NULL,
  ran_at        DATETIME NOT NULL,
  PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='每次对账运行的留痕';
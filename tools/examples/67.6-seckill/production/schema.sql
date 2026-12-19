CREATE TABLE stock (
  sku VARCHAR(32) PRIMARY KEY,
  stock INT UNSIGNED NOT NULL
) ENGINE=InnoDB;

CREATE TABLE orders (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  user_id VARCHAR(32) NOT NULL,
  sku VARCHAR(32) NOT NULL,
  token VARCHAR(64) NOT NULL UNIQUE
) ENGINE=InnoDB;

INSERT INTO stock(sku, stock) VALUES
  ('sku-100', 100),
  ('sku-timeout', 5),
  ('sku-zero', 0),
  ('sku-one', 1);
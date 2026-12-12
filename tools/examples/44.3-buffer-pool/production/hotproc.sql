USE luban443;
DROP PROCEDURE IF EXISTS hotread;
DELIMITER //
CREATE PROCEDURE hotread(IN n INT, IN span INT)
BEGIN
  DECLARE i INT DEFAULT 0;
  DECLARE v INT;
  WHILE i < n DO
    SET v = (i % span) + 1;
    SELECT amount INTO @x FROM orders WHERE id = v;
    SET i = i + 1;
  END WHILE;
END//
DELIMITER ;

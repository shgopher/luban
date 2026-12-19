\echo == 0. 种子：站点 S1、4 名在线骑手 R1~R4 + 1 名请假 R5、8 张即配订单 ==
INSERT INTO station VALUES ('S1', '城东站');
INSERT INTO rider VALUES
 ('R1','S1','online',6), ('R2','S1','online',6), ('R3','S1','online',6),
 ('R4','S1','online',6), ('R5','S1','offline',6);
INSERT INTO delivery_order(order_id, station_id, x, y, weight_box, win_start, win_end) VALUES
 ('O1','S1',2.50,1.25,2, 0,40),
 ('O2','S1',5.00,2.50,2,10,50),
 ('O3','S1',1.25,5.00,1,15,60),
 ('O4','S1',7.50,5.00,2,20,70),
 ('O5','S1',3.75,3.75,1, 0,45),
 ('O6','S1',6.25,1.25,2,25,75),
 ('O7','S1',0.50,2.00,1, 5,25),
 ('O8','S1',8.00,6.50,2,30,90);
SELECT order_id, weight_box AS 箱, win_start AS 窗起, win_end AS 窗止, status FROM delivery_order ORDER BY order_id;

\echo == 1. 反例：无约束派单草稿表，把 6 单全塞给 R1（重量 10 箱 > 容量 6 箱）==
INSERT INTO assignment_naive VALUES
 ('O1','R1'),('O2','R1'),('O3','R1'),('O4','R1'),('O5','R1'),('O6','R1');
SELECT a.rider_id, count(*) AS 单数, sum(d.weight_box) AS 箱数,
       (SELECT capacity_box FROM rider WHERE rider_id = 'R1') AS 容量,
       CASE WHEN sum(d.weight_box) > (SELECT capacity_box FROM rider WHERE rider_id = 'R1')
            THEN '超容量照收' ELSE '合规' END AS 结果
  FROM assignment_naive a JOIN delivery_order d USING (order_id)
 WHERE a.rider_id = 'R1' GROUP BY a.rider_id;

\echo == 2. 派单函数的四道关：离线被拦、容量被拦、超时被拦、正常通过 ==
DO $$ BEGIN
  PERFORM assign_order('O8', 'R5');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
SELECT assign_order('O1', 'R1') AS 派1;
SELECT assign_order('O2', 'R1') AS 派2;
SELECT assign_order('O3', 'R1') AS 派3;
DO $$ BEGIN
  PERFORM assign_order('O7', 'R1');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
DO $$ BEGIN
  PERFORM assign_order('O6', 'R1');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;

\echo == 3. 批量派单：剩余待派订单按时间窗截止升序，逐单试派（容量最轻的在线骑手先试），接不住的转第三方 ==
SELECT * FROM dispatch_orders('S1') AS 派单结果_已派_转三方;
SELECT a.rider_id, a.seq, a.order_id, a.eta_min AS ETA, d.win_end AS 窗止, a.late AS 超时
  FROM assignment a JOIN delivery_order d USING (order_id)
 ORDER BY a.rider_id, a.seq;
SELECT status, count(*) FROM delivery_order GROUP BY status ORDER BY status;

\echo == 4. 异常：骑手 R2 临时请假下线，名下订单回池，再派 ==
SELECT rider_offline('R2') AS 回池单数;
SELECT order_id, status FROM delivery_order WHERE status = 'pending' ORDER BY order_id;
SELECT * FROM dispatch_orders('S1') AS 重派结果_已派_转三方;
SELECT a.rider_id, a.seq, a.order_id, a.eta_min AS ETA, d.win_end AS 窗止, a.late AS 超时
  FROM assignment a JOIN delivery_order d USING (order_id)
 ORDER BY a.rider_id, a.seq;
SELECT order_id, status FROM delivery_order WHERE status <> 'assigned' ORDER BY order_id;

\echo == 5. 改派：把 O8 改派给 R5（离线）与 R1（已满 6 箱），都被拦且原分配保持不变 ==
DO $$ BEGIN
  PERFORM reassign_order('O8', 'R5');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
SELECT a.rider_id AS O8当前骑手 FROM assignment a WHERE a.order_id = 'O8';
DO $$ BEGIN
  PERFORM reassign_order('O8', 'R1');
EXCEPTION WHEN raise_exception THEN RAISE NOTICE '被拦截: %', SQLERRM; END $$;
SELECT a.rider_id AS O8当前骑手_仍为原分配 FROM assignment a WHERE a.order_id = 'O8';

\echo == 6. 终态：骑手工作台与派单日志 ==
SELECT * FROM rider_workload;
SELECT id, action, order_id, rider_id, detail FROM dispatch_log ORDER BY id;
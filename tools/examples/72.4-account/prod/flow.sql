INSERT INTO account (account_id, home_region) VALUES ('A-EU','eu'), ('B-JP','jp');
INSERT INTO account_route (account_id, home_region, generation) VALUES ('A-EU','eu',1), ('B-JP','jp',1);

\echo == 1. 登录路由：从美国登录仍回 home=eu ==
SELECT * FROM request_route('A-EU', 0);

\echo == 2. 区域权限：EU 账号读 US 资源被拒 ==
SELECT authorize_region('A-EU','us');
SELECT authorize_region('A-EU','eu');

\echo == 3. 迁移：冻结 → 写入被拒 → 校验失败保持原归属 → 校验通过 ==
SELECT begin_move('M1','A-EU','us');
SELECT write_account('A-EU');
SELECT verify_copy('M1', 1198, true);
SELECT move_id, state FROM region_move WHERE move_id = 'M1';
SELECT home_region, region_gen, write_frozen FROM account WHERE account_id = 'A-EU';
SELECT begin_move('M1R','A-EU','us');
SELECT verify_copy('M1R', 1200, true);

\echo == 4. 切换 + 挡旧缓存 + 可回滚 ==
SELECT cutover_move('M1R');
SELECT * FROM request_route('A-EU', 1);
SELECT * FROM request_route('A-EU', 2);
SELECT rollback_move('M1R');
SELECT * FROM request_route('A-EU', 3);
SELECT account_id, home_region, region_gen, write_frozen FROM account WHERE account_id = 'A-EU';

\echo == 5. 再迁移一次：新区域写入后不可回滚 ==
SELECT begin_move('M2','A-EU','us');
SELECT verify_copy('M2', 1200, true);
SELECT cutover_move('M2');
SELECT write_account('A-EU');
SELECT rollback_move('M2');
SELECT account_id, home_region, region_gen, write_frozen, writes_since_move FROM account WHERE account_id = 'A-EU';

\echo == 6. 失败路径：未校验就切换 / 未知账号 ==
SELECT begin_move('M3','B-JP','us');
SELECT cutover_move('M3');
SELECT verify_copy('M3', 1200, false);
SELECT write_frozen FROM account WHERE account_id = 'B-JP';
SELECT * FROM request_route('NO-SUCH', 0);

\echo == 最终表 ==
SELECT account_id, home_region, region_gen, write_frozen, writes_since_move FROM account ORDER BY account_id;
SELECT account_id, home_region, generation FROM account_route ORDER BY account_id;
SELECT move_id, account_id, from_region, to_region, state, cutover_gen FROM region_move ORDER BY move_id;

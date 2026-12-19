\echo == 通道表（真实本地支付方式与费率样例）==
INSERT INTO pay_channel (channel_id, method, country, currency, fee_bps, fixed_fee, min_amount, max_amount, priority, enabled) VALUES
 ('nl_ideal',  'ideal', 'NL', 'EUR', 30,  29, 1, 50000,   1, true),
 ('nl_card_a', 'card',  'NL', 'EUR', 140, 25, 1, 500000,  1, true),
 ('nl_card_b', 'card',  'NL', 'EUR', 160, 20, 1, 500000,  2, true),
 ('br_pix',    'pix',   'BR', 'BRL', 99,  0,  1, 1000000, 1, true),
 ('br_card',   'card',  'BR', 'BRL', 450, 30, 1, 500000,  1, false),
 ('in_upi',    'upi',   'IN', 'INR', 0,   0,  1, 100000,  1, true),
 ('in_card',   'card',  'IN', 'INR', 200, 0,  1, 500000,  1, true),
 ('us_card',   'card',  'US', 'USD', 290, 30, 1, 9999999, 1, true);
SELECT channel_id, method, country, currency, fee_bps, fixed_fee, max_amount, enabled
  FROM pay_channel ORDER BY country, channel_id;

\echo == 1. 通道选择与费率：荷兰 €49.90 走 iDEAL vs card ==
SELECT route_channel('NL', 'ideal', 'EUR', 4990) AS chosen;
SELECT * FROM quote_fee(route_channel('NL', 'ideal', 'EUR', 4990), 4990);
SELECT route_channel('NL', 'card', 'EUR', 4990) AS chosen;
SELECT * FROM quote_fee(route_channel('NL', 'card', 'EUR', 4990), 4990);

\echo == 2. 创建支付单 + 幂等 ==
SELECT create_intent('pi-nl-1', 'idem-nl-1', 'NL', 'ideal', 'EUR', 4990, '2026-12-18');
SELECT create_intent('pi-nl-1b', 'idem-nl-1', 'NL', 'ideal', 'EUR', 4990, '2026-12-18');
SELECT intent_id, channel_id, amount_cents, status FROM payment_intent WHERE idem_key = 'idem-nl-1';

\echo == 3. 回调：authorized → captured；重复回调忽略；越界迁移被拒 ==
SELECT pay_callback('evt-1', 'nl_ideal', 'pi-nl-1', 'authorized');
SELECT pay_callback('evt-2', 'nl_ideal', 'pi-nl-1', 'captured');
SELECT pay_callback('evt-2', 'nl_ideal', 'pi-nl-1', 'captured');
SELECT pay_callback('evt-3', 'nl_ideal', 'pi-nl-1', 'authorized');

\echo == 4. 本地通道停用：巴西 card 无可用通道，pix 可路由 ==
SELECT route_channel('BR', 'card', 'BRL', 12000);
SELECT route_channel('BR', 'pix', 'BRL', 12000);
SELECT create_intent('pi-br-1', 'idem-br-1', 'BR', 'pix', 'BRL', 12000, '2026-12-18');
SELECT pay_callback('evt-br-1', 'br_pix', 'pi-br-1', 'authorized');
SELECT pay_callback('evt-br-2', 'br_pix', 'pi-br-1', 'captured');

\echo == 5. 限额：印度 UPI ₹1500 超单笔上限；₹500 可走 ==
SELECT route_channel('IN', 'upi', 'INR', 150000);
SELECT route_channel('IN', 'upi', 'INR', 50000);
SELECT create_intent('pi-in-1', 'idem-in-1', 'IN', 'upi', 'INR', 50000, '2026-12-18');
SELECT pay_callback('evt-in-1', 'in_upi', 'pi-in-1', 'authorized');
SELECT pay_callback('evt-in-2', 'in_upi', 'pi-in-1', 'captured');

\echo == 6. 美国卡支付 + 拒付（结算前登记）==
SELECT create_intent('pi-us-1', 'idem-us-1', 'US', 'card', 'USD', 25000, '2026-12-18');
SELECT pay_callback('evt-us-1', 'us_card', 'pi-us-1', 'authorized');
SELECT pay_callback('evt-us-2', 'us_card', 'pi-us-1', 'captured');
SELECT open_chargeback('cb-us-1', 'pi-us-1', 12000, 1500, '2026-12-19');
SELECT open_chargeback('cb-us-2', 'pi-us-1', 12000, 1500, '2026-12-19');
SELECT intent_id, cb_id, amount_cents, fee_cents, status FROM chargeback;

\echo == 7. 结算：BRL → USD（dry-run 然后提交）==
SELECT run_settlement('B-BRL-001', 'BRL', 'USD', 5432100, '2026-12-18', true);
SELECT run_settlement('B-BRL-001', 'BRL', 'USD', 5432100, '2026-12-18', false);
SELECT post_batch('B-BRL-001');
SELECT batch_id, intent_id, gross_cents, fee_cents, chargeback_cents, net_cents, settle_cents
  FROM settlement_item WHERE batch_id = 'B-BRL-001';
SELECT batch_id, local_currency, settle_currency, fx_rate_micro, status
  FROM settlement_batch ORDER BY batch_id;

\echo == 8. 结算：USD → USD，拒付 13500 抵扣净额 ==
SELECT run_settlement('B-USD-001', 'USD', 'USD', 1000000, '2026-12-18', false);
SELECT post_batch('B-USD-001');
SELECT batch_id, intent_id, gross_cents, fee_cents, chargeback_cents, net_cents, settle_cents
  FROM settlement_item WHERE batch_id = 'B-USD-001';

\echo == 9. 回滚批次：B-USD-001 reversed，释放支付单后重结 ==
SELECT rollback_batch('B-USD-001');
SELECT batch_id, status FROM settlement_batch WHERE batch_id = 'B-USD-001';
SELECT count(*) AS items_after_rollback FROM settlement_item WHERE batch_id = 'B-USD-001';
SELECT run_settlement('B-USD-002', 'USD', 'USD', 1000000, '2026-12-19', false);
SELECT batch_id, intent_id, net_cents, settle_cents FROM settlement_item WHERE batch_id = 'B-USD-002';
SELECT post_batch('B-USD-002');

\echo == 10. 通道开关可退：停用 nl_card_a → 落 nl_card_b；恢复 → 回 nl_card_a ==
SELECT set_channel_enabled('nl_card_a', false);
SELECT route_channel('NL', 'card', 'EUR', 4990) AS after_disable;
SELECT set_channel_enabled('nl_card_a', true);
SELECT route_channel('NL', 'card', 'EUR', 4990) AS after_enable;

\echo == 11. 失败路径：未 captured 不能拒付 ==
SELECT create_intent('pi-nl-2', 'idem-nl-2', 'NL', 'ideal', 'EUR', 1990, '2026-12-19');
SELECT open_chargeback('cb-bad-1', 'pi-nl-2', 100, 0, '2026-12-19');

\echo == 最终：支付单与结算批次 ==
SELECT intent_id, country, method, currency, amount_cents, channel_id, status
  FROM payment_intent ORDER BY intent_id;
SELECT batch_id, local_currency, settle_currency, fx_rate_micro, status
  FROM settlement_batch ORDER BY batch_id;
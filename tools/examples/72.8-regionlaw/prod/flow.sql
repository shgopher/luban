\echo == 初始资料（地区代码与名单为虚构示例；真实上线以官方清单为准）==
INSERT INTO sanction_list VALUES ('SAN-01', 'region', '示例制裁地区代码');
INSERT INTO region_content_block VALUES ('US-UT', 'gambling', '州法禁止线上赌博');
INSERT INTO age_rule VALUES ('DE', 16, 16), ('US', 13, 13), ('JP', 18, 18);
INSERT INTO adequacy_region VALUES ('DE'), ('FR'), ('JP');
INSERT INTO content_item (content_id, age_rating, tags, data_class) VALUES
 ('C-100', 18, '{adult}',    'public'),
 ('C-200', 0,  '{gambling}', 'public'),
 ('C-300', 0,  '{}',         'public'),
 ('C-400', 0,  '{}',         'personal'),
 ('C-500', 13, '{}',         'public'),
 ('C-600', 0,  '{}',         'public');

\echo == 1. 区域内容准入：6 类判定 ==
SELECT 'C-100 DE age15' AS label, * FROM evaluate_access('C-100', 'DE', 15, false, false);
SELECT 'C-100 DE age17' AS label, * FROM evaluate_access('C-100', 'DE', 17, false, false);
SELECT 'C-200 US-UT'    AS label, * FROM evaluate_access('C-200', 'US-UT', 25, false, false);
SELECT 'C-200 US-NY'    AS label, * FROM evaluate_access('C-200', 'US-NY', 25, false, false);
SELECT 'C-300 SAN-01'   AS label, * FROM evaluate_access('C-300', 'SAN-01', 25, false, false);
SELECT 'C-400 US no-consent' AS label, * FROM evaluate_access('C-400', 'US', 25, false, false);
SELECT 'C-400 US consent'    AS label, * FROM evaluate_access('C-400', 'US', 25, true, false);
SELECT 'C-500 US age11 no-parental' AS label, * FROM evaluate_access('C-500', 'US', 11, false, false);
SELECT 'C-500 US age11 parental'    AS label, * FROM evaluate_access('C-500', 'US', 11, false, true);

\echo == 2. 下架流程：24h 内完成 通知 → 限制 → 通知；限制期间拦截 ==
SELECT open_takedown('TK-001', 'C-600', 'DE', 'court_order', '2026-12-18 10:00+00', 24);
SELECT move_takedown('TK-001', 'validate', 'trust-safety', NULL, '2026-12-18 11:00+00');
SELECT move_takedown('TK-001', 'preserve_evidence', 'trust-safety', 'sha256:ab12cd34', '2026-12-18 12:00+00');
SELECT move_takedown('TK-001', 'restrict', 'trust-safety', '法院临时禁令', '2026-12-18 16:00+00');
SELECT move_takedown('TK-001', 'notify', 'trust-safety', NULL, '2026-12-18 16:05+00');
SELECT 'C-600 DE restricted' AS label, * FROM evaluate_access('C-600', 'DE', 25, false, false);
SELECT ticket_id, state, evidence_hash, due_at FROM takedown_ticket WHERE ticket_id = 'TK-001';

\echo == 3. 非法迁移被拒：notified 不能直接回 validated ==
UPDATE takedown_ticket SET state = 'validated' WHERE ticket_id = 'TK-001';

\echo == 4. 申诉复核：appeal → start_review → restore，限制解除 ==
SELECT move_takedown('TK-001', 'appeal', 'publisher', '提交反通知', '2026-12-19 10:00+00');
SELECT move_takedown('TK-001', 'start_review', 'trust-safety', NULL, '2026-12-19 11:00+00');
SELECT move_takedown('TK-001', 'restore', 'legal-review', '复核认定误判', '2026-12-19 16:00+00');
SELECT 'C-600 DE restored' AS label, * FROM evaluate_access('C-600', 'DE', 25, false, false);
SELECT ticket_id, state, decision_note FROM takedown_ticket WHERE ticket_id = 'TK-001';

\echo == 5. SLA 超时：TK-002 超 24h 未处置 ==
SELECT open_takedown('TK-002', 'C-600', 'FR', 'user_report', '2026-12-18 10:00+00', 24);
SELECT move_takedown('TK-002', 'validate', 'trust-safety', NULL, '2026-12-18 11:00+00');
SELECT * FROM overdue_tickets('2026-12-20 10:00+00');

\echo == 6. 可退开关：enforce → observe，只记不拦 ==
SELECT set_policy_mode('observe');
SELECT 'C-100 DE age15 observe' AS label, * FROM evaluate_access('C-100', 'DE', 15, false, false);
SELECT set_policy_mode('enforce');
SELECT 'C-100 DE age15 enforce' AS label, * FROM evaluate_access('C-100', 'DE', 15, false, false);

\echo == 7. 审计日志（append-only 证据链）==
SELECT to_char(at AT TIME ZONE 'UTC', 'MM-DD HH24:MI') AS utc, actor, action, detail
  FROM audit_log ORDER BY log_id;

\echo == 最终工单表 ==
SELECT ticket_id, content_id, region, state, evidence_hash, decision_note FROM takedown_ticket ORDER BY ticket_id;
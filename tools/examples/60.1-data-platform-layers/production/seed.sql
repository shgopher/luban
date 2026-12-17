-- 与原理版同一组样例数据：7 个数据集、6 条任务
INSERT INTO datasets (name, layer, owner, sla_minutes, classification, retention_days) VALUES
  ('ods_payments',          'ODS', 'pay-eng',   0,   'L4', 0),
  ('dwd_trade_order_di',    'DWD', 'dw-trade',  15,  'L3', 1095),
  ('dwd_user_profile',      'DWD', 'dw-user',   60,  'L3', 1095),
  ('dws_trade_sales_1d',    'DWS', 'dw-trade',  30,  'L2', 1095),
  ('dws_user_value_1d',     'DWS', '',          60,  'L3', 730),
  ('ads_finance_report',    'ADS', 'fin-team',  120, 'L3', 1825),
  ('ml_churn_feature',      'APP', 'ml-team',   60,  'L3', 365);

INSERT INTO pipelines (name, owner, output_dataset) VALUES
  ('finance_report', 'fin-team', 'ads_finance_report'),
  ('sales_daily',    'dw-trade', 'dws_trade_sales_1d'),
  ('user_value',     'dw-user',  'dws_user_value_1d'),
  ('churn_feature',  'ml-team',  'ml_churn_feature'),
  ('ops_backfill',   '',         'dwd_user_profile'),
  ('share_feature',  'bi-team',  'ads_finance_report');

INSERT INTO pipeline_inputs (pipeline, dataset) VALUES
  ('finance_report', 'ods_payments'),
  ('sales_daily',    'dwd_trade_order_di'),
  ('user_value',     'dwd_user_profile'),
  ('user_value',     'dws_trade_sales_1d'),
  ('churn_feature',  'ads_finance_report'),
  ('ops_backfill',   'ads_finance_report'),
  ('share_feature',  'ml_churn_feature');
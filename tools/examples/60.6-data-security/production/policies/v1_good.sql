-- 策略 v1：未设置 app.tenant 时返回 0 行（fail-closed）
DROP POLICY tenant_isolation ON orders;
CREATE POLICY tenant_isolation ON orders
  FOR SELECT TO app_owner, mask_owner, analyst, support, finance
  USING (tenant_id = current_setting('app.tenant', true));
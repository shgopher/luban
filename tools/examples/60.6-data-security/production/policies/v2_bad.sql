-- 策略 v2（事故版）：为了兼容没设置租户的旧客户端，把「未设置」当成放行
DROP POLICY tenant_isolation ON orders;
CREATE POLICY tenant_isolation ON orders
  FOR SELECT TO app_owner, mask_owner, analyst, support, finance
  USING (
    current_setting('app.tenant', true) IS NULL
    OR tenant_id = current_setting('app.tenant', true)
  );
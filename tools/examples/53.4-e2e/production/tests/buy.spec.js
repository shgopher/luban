// 稳定版：API 造数 + 语义选择器 + 等条件 + 页面与后端双断言。
const { test, expect, request } = require('@playwright/test');

test('主链路：下单 → 支付 → 页面与后端状态一致', async ({ page, baseURL }) => {
  // Given：API 造数，不点 UI
  const api = await request.newContext({ baseURL });
  const created = await (await api.post('/api/orders', { data: { sku: 'book', qty: 2 } })).json();
  expect(created.total).toBe(2000);

  // When：只做一个用户动作——点"支付"（按角色语义，不是第几个 div）
  await page.goto(`/orders/${created.id}`);
  await page.getByRole('button', { name: '支付' }).click();

  // Then：断言用户可见结果，用等条件而不是固定 sleep
  await expect(page.getByTestId('status')).toHaveText('已支付');
  // 再断言后端真实状态——防止"页面改了、库没改"的假阳性
  const backend = await (await api.get(`/api/orders/${created.id}`)).json();
  expect(backend.status).toBe('paid');
});

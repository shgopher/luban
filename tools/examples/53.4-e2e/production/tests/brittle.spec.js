// 脆弱版：CSS 绑 DOM 结构 + 固定 sleep + 只断言页面文字。
// 这个用例故意写成反模式，用来演示"前端改版"和"后端故障"两种情况它都会骗过你。
const { test, expect, request } = require('@playwright/test');

test('脆弱：用第 n 个 div 定位 + sleep', async ({ page, baseURL }) => {
  const api = await request.newContext({ baseURL });
  const created = await (await api.post('/api/orders', { data: { sku: 'book', qty: 2 } })).json();

  const v2 = process.env.E2E_V2 === '1' ? '?v2=1' : '';
  await page.goto(`/orders/${created.id}${v2}`);
  await page.waitForTimeout(1000); // 固定睡 1 秒，网络快也白等
  // 绑结构：第 2 个 .field 里的按钮。前端一改版（v2），按钮挪到第 4 个，定位就失效。
  await page.locator('#app .field:nth-of-type(2) button').click();
  await expect(page.getByTestId('status')).toHaveText('已支付');
  // 没有后端断言：库里 status 没变也发现不了。
});

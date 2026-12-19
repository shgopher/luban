import { makeItems, ItemList } from '../items.js';

// 每个请求都重新渲染：不缓存，输出里带请求时刻
export const dynamic = 'force-dynamic';

export default function Page() {
  const items = makeItems(100);
  return (
    <main>
      <h1>逐请求 SSR 页面</h1>
      <p id="built">{new Date().toISOString()}</p>
      <ItemList items={items} />
    </main>
  );
}
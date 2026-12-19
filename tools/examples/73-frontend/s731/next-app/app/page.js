import { makeItems, ItemList } from './items.js';

// 没写 dynamic / revalidate 的页面，默认在构建期渲染成静态 HTML（SSG）
export default function Page() {
  const items = makeItems(100);
  return (
    <main>
      <h1>条目列表</h1>
      <p className="meta">共 {items.length} 条</p>
      <ItemList items={items} />
    </main>
  );
}
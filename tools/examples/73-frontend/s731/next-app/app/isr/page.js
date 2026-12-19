import { makeItems, ItemList } from '../items.js';

// 60 秒后允许后台重建：这段时间里访问者拿到的是旧 HTML
export const revalidate = 60;

export default function Page() {
  const items = makeItems(100);
  return (
    <main>
      <h1>ISR 页面</h1>
      {/* 单独一个元素放时间戳：React 在文本节点之间会插 <!-- --> 分隔符，混在一起不好 grep */}
      <p id="built">{new Date().toISOString()}</p>
      <ItemList items={items} />
    </main>
  );
}
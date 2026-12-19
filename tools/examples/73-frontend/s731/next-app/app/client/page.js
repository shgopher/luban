'use client';

import { useEffect, useState } from 'react';

// 服务端只发一个空壳：HTML 里只有 loading…，数据要等 JS 在浏览器里跑起来才去取
export default function Page() {
  const [items, setItems] = useState(null);

  useEffect(() => {
    fetch('/api/items')
      .then((r) => r.json())
      .then((d) => setItems(d.items));
  }, []);

  if (!items) return <p>loading…</p>;

  return (
    <main>
      <h1>客户端渲染页面</h1>
      <ul className="items">
        {items.map((it) => (
          <li key={it.id}>
            <h2>{it.title}</h2>
            <p>{it.summary}</p>
            <span>{it.author}</span>
          </li>
        ))}
      </ul>
    </main>
  );
}
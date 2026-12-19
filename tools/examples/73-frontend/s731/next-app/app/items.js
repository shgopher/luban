// 四个路由共用同一份数据，保证「同一份内容」这个前提成立
export function makeItems(n = 100) {
  return Array.from({ length: n }, (_, i) => ({
    id: i + 1,
    title: `条目 ${String(i + 1).padStart(3, '0')} 的标题文本`,
    author: `作者-${(i + 1) % 7 + 1}`,
    summary: `这是第 ${i + 1} 条记录的摘要文本，用来占位真实列表页的内容密度，长度稳定可控。`,
  }));
}

export function ItemList({ items }) {
  return (
    <ul className="items">
      {items.map((it) => (
        <li key={it.id}>
          <h2>{it.title}</h2>
          <p>{it.summary}</p>
          <span>{it.author}</span>
        </li>
      ))}
    </ul>
  );
}
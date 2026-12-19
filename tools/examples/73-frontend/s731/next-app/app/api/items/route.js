import { makeItems } from '../../items.js';

// 与 /client 配合：客户端页面在浏览器里跑起来后请求这里
export const dynamic = 'force-dynamic';

export async function GET() {
  return Response.json({ items: makeItems(100) });
}
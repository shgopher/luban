// 流式 SSR 的最小演示：先把骨架发出去，慢数据后补。
// 用来解释「首字节早、总时长不变」这件事。
// 跑法：node stream.js  然后
//   curl -s -o /dev/null -w 'first_byte=%{time_starttransfer} total=%{time_total}\n' 127.0.0.1:3001
const http = require('node:http');

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

http
  .createServer(async (req, res) => {
    // 分块传输：不写 content-length，浏览器收到一段就能先画一段
    res.writeHead(200, { 'content-type': 'text/html; charset=utf-8', 'transfer-encoding': 'chunked' });

    res.write('<!doctype html><html><body><h1>商品页</h1><p>标题与价格先到</p>'); // 第 1 段：骨架
    await sleep(800); // 模拟一个慢依赖（比如评论服务）
    res.write('<section id="reviews">200 条评论</section></body></html>'); // 第 2 段：慢数据
    res.end();
  })
  .listen(3001, '127.0.0.1', () => console.log('http://127.0.0.1:3001'));
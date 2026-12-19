// 时间的三种 wire 写法在浏览器/Node 里的解析结果。
// 运行：node time.mjs（再换 TZ=Asia/Shanghai 跑一次对比第三行）
const zoned = new Date('2026-11-21T19:00:00+08:00');
const utc = new Date('2026-11-21T19:00:00Z');
const local = new Date('2026-11-21T19:00:00');
const seconds = new Date(1795258800);

console.log('TZ =', Intl.DateTimeFormat().resolvedOptions().timeZone);
console.log('+08:00 =>', zoned.toISOString(), '| ms =', zoned.getTime());
console.log('Z      =>', utc.toISOString(), '| ms =', utc.getTime());
console.log('无偏移 =>', local.toISOString(), '| ms =', local.getTime());
console.log('秒号   =>', seconds.toISOString(), '| ms =', seconds.getTime());
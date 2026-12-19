// 序列化成本实测：同一份 ~1.08 MiB 的业务对象，在 Node 里量 JSON 与 structuredClone。
// 跑法：node bridge/json-bench.mjs
// 口径：每轮 20 次取中位数，5 轮再取中位；先热身 3 次丢弃。
function makeRecords(n = 3629) {
  let s = 42;
  const rnd = () => (s = (s * 1664525 + 1013904223) >>> 0) / 4294967296;
  const statuses = ['created', 'paid', 'packed', 'shipped', 'delivered'];
  const cities = ['北京', '上海', '广州', '深圳', '杭州', '成都', '西安', '武汉'];
  const recs = [];
  for (let i = 0; i < n; i++) {
    recs.push({
      id: 'ORD-' + String(2026000000 + i),
      user: { uid: 100000 + (i % 90000), nickname: 'U' + i, level: i % 5 },
      items: Array.from({ length: 1 + (i % 2) }, (_, k) => ({
        sku: 'SKU-' + (10000 + ((i * 7 + k * 13) % 9000)),
        name: '商品' + ((i * 17 + k) % 997),
        qty: 1 + ((i + k) % 5),
        price: Math.round(rnd() * 100000) / 100,
      })),
      address: { province: cities[i % 8], city: cities[(i * 3) % 8], street: '路' + (i % 300), zip: String(100000 + (i % 899999)) },
      amount: Math.round(rnd() * 1000000) / 100,
      status: statuses[i % 5],
      createdAt: 1760000000000 + i * 1000,
    });
  }
  return recs;
}

const data = makeRecords();
const json = JSON.stringify(data);
const bytes = Buffer.byteLength(json, 'utf8');
const mib = bytes / 1048576;
const now = () => Number(process.hrtime.bigint()) / 1e6;
const median = (a) => { const s = [...a].sort((x, y) => x - y); return s[Math.floor(s.length / 2)]; };

function bench(fn, iters = 20) {
  for (let i = 0; i < 3; i++) fn();
  const ts = [];
  for (let i = 0; i < iters; i++) { const t0 = now(); fn(); ts.push(now() - t0); }
  return median(ts);
}

const rounds = { stringify: [], parse: [], roundtrip: [], clone: [] };
for (let r = 0; r < 5; r++) {
  rounds.stringify.push(bench(() => JSON.stringify(data)));
  rounds.parse.push(bench(() => JSON.parse(json)));
  rounds.roundtrip.push(bench(() => JSON.parse(JSON.stringify(data))));
  rounds.clone.push(bench(() => structuredClone(data)));
}
const med = Object.fromEntries(Object.entries(rounds).map(([k, v]) => [k, median(v)]));
console.log(JSON.stringify({
  runtime: `node ${process.version}`,
  records: data.length,
  bytes,
  mib: Number(mib.toFixed(2)),
  rounds,
  median_ms: Object.fromEntries(Object.entries(med).map(([k, v]) => [k, Number(v.toFixed(2))])),
  throughput_mib_per_s: Number((mib / (med.roundtrip / 1000)).toFixed(1)),
  ms_per_kib: Number((med.roundtrip / (bytes / 1024)).toFixed(4)),
}, null, 2));
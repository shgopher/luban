// 73.4 的 JS 精度行为在 73 章概论的独立复验：
// 跑法：node precision.mjs（远程用 node:22-bookworm 容器）
const parsed = JSON.parse('{"id":9007199254740993}');
console.log('Number.MAX_SAFE_INTEGER =', Number.MAX_SAFE_INTEGER);
console.log('parsed.id =', parsed.id);
console.log('parsed.id === 9007199254740993 ?', parsed.id === 9007199254740993);
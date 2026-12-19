// 按 HTTP status + 业务 code 分类：每个分支都不崩、都不静默重试。
// 运行：node errors.mjs
function classify(status, body, networkError) {
  if (networkError) return { category: 'network', retryable: true };
  const code = body?.code ?? '';
  if (status === 401 && code === 'token_expired') return { category: 'reauth', retryable: true };
  if (status === 429) return { category: 'throttled', retryable: true, retryAfter: body?.retryAfter ?? 1 };
  if (status >= 400 && status < 500) return { category: 'business', retryable: false };
  return { category: 'unknown', retryable: false };
}

console.log('网络失败       ->', classify(0, null, true));
console.log('401 token 过期 ->', classify(401, { code: 'token_expired' }));
console.log('429 限流       ->', classify(429, { code: 'rate_limited', retryAfter: 2 }));
console.log('418 契约外码   ->', classify(418, { code: 'teapot' }));
console.log('500 服务端     ->', classify(500, { code: 'internal' }));
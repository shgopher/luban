import { defineConfig } from 'orval';

// v1.json -> 前端可提交的 TS 类型与 fetch 客户端；输出物由 CI 重生成并做 diff 门禁。
export default defineConfig({
  orders: {
    input: { target: '../openapi/v1.json' },
    output: {
      mode: 'split',
      target: './src/api/generated/orders.ts',
      schemas: './src/api/generated/model',
      client: 'fetch',
    },
  },
});
import http from 'k6/http';
import { check } from 'k6';

// 开环定速：到达速率由脚本决定，服务变慢也不会自动减速。
// 20 rps 日常 → 5 秒拉升 → 240 rps 尖峰 20 秒 → 回落。
export const options = {
  scenarios: {
    burst: {
      executor: 'ramping-arrival-rate',
      startRate: 20,
      timeUnit: '1s',
      preAllocatedVUs: 30,
      maxVUs: 200,
      stages: [
        { duration: '10s', target: 20 },
        { duration: '5s', target: 240 },
        { duration: '20s', target: 240 },
        { duration: '5s', target: 20 },
        { duration: '10s', target: 20 },
      ],
    },
  },
};

export default function () {
  const res = http.get('http://luban572-app:8080/order', { timeout: '2s' });
  check(res, { 'status 200': (r) => r.status === 200 });
}
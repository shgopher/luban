import http from 'k6/http';
import { check } from 'k6';

const url = __ENV.URL || 'http://127.0.0.1:18081/health';
const limit = Number(__ENV.P99_LIMIT_MS || 200);

export const options = {
  vus: Number(__ENV.VUS || 100),
  duration: __ENV.DURATION || '10s',
  thresholds: {
    http_req_duration: [`p(99)<${limit}`],
    http_req_failed: ['rate<0.01'],
  },
  summaryTrendStats: ['avg', 'p(95)', 'p(99)', 'max'],
};

export default function () {
  const r = http.get(url);
  check(r, { 'status is 200': (x) => x.status === 200 });
}

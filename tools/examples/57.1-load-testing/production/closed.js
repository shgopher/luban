import http from 'k6/http';
import { check } from 'k6';

export const options = {
  scenarios: {
    closed: { executor: 'constant-vus', vus: 8, duration: '6s' },
  },
  summaryTrendStats: ['avg', 'med', 'p(95)', 'p(99)', 'max'],
  thresholds: {
    http_req_failed: [{ threshold: 'rate<0.05', abortOnFail: true }],
  },
};

export default function () {
  const res = http.get('http://luban571-target:8080/work');
  check(res, { 'status is 200': (r) => r.status === 200 });
}
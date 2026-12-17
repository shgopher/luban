import http from 'k6/http';

export const options = {
  scenarios: {
    stop: {
      executor: 'constant-arrival-rate',
      rate: 80,
      timeUnit: '1s',
      duration: '10s',
      preAllocatedVUs: 40,
      maxVUs: 160,
    },
  },
  thresholds: {
    http_req_failed: [{ threshold: 'rate<0.05', abortOnFail: true }],
  },
};

export default function () {
  http.get('http://luban571-target:8080/work');
}
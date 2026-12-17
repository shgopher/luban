import http from 'k6/http';

export const options = {
  scenarios: {
    starve: {
      executor: 'constant-arrival-rate',
      rate: 80,
      timeUnit: '1s',
      duration: '3s',
      preAllocatedVUs: 2,
      maxVUs: 2,
    },
  },
};

export default function () {
  http.get('http://luban571-target:8080/work');
}
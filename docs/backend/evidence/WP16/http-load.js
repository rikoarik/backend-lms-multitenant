import { fail, sleep } from 'k6';
import { vu } from 'k6/execution';
import http from 'k6/http';
import { Trend } from 'k6/metrics';

const base = __ENV.WP16_LOAD_BASE;
const email = __ENV.WP16_LOAD_EMAIL;
const tenantId = __ENV.WP16_LOAD_TENANT_ID;
const tenantSlug = __ENV.WP16_LOAD_TENANT_SLUG;
const vus = Number(__ENV.WP16_LOAD_VUS || '500');
// Default outside the working tree: the drill runs k6 with CWD set to the repo
// root, so a bare relative default would write the summary into the tree.
const summaryPath = __ENV.WP16_LOAD_SUMMARY || '/tmp/wp16-http-load-summary.json';

if (!/^http:\/\/127\.0\.0\.1:[0-9]+\/api\/v1$/.test(base) ||
    !/^wp16-owner-[0-9]+@example\.com$/.test(email) || !/^wp16-main-[0-9]+$/.test(tenantSlug) ||
    !/^[0-9a-f-]{36}$/.test(tenantId) || !Number.isInteger(vus) || vus < 1 || vus > 500) {
  throw new Error('Expected a loopback WP16 API, its synthetic owner and tenant, and 1–500 sessions');
}

const tenantPath = `/tenants/${tenantSlug}`;
const operations = [
  { name: 'list_courses', method: 'GET', path: `${tenantPath}/learning/courses`, p95: 500 },
  { name: 'list_calendar', method: 'GET', path: `${tenantPath}/learning/calendar`, p95: 500 },
  { name: 'save_workspace', method: 'PATCH', path: '/account/workspace', p95: 1000 },
];
const thresholds = { 'http_req_failed{phase:load}': ['rate==0'] };
const latency = new Trend('operation_latency', true);
for (const operation of operations) {
  thresholds[`operation_latency{name:${operation.name}}`] = [`p(95)<=${operation.p95}`];
  thresholds[`http_req_duration{name:${operation.name}}`] = ['min>=0'];
  thresholds[`http_reqs{name:${operation.name}}`] = ['count>0'];
}

export const options = {
  scenarios: { api: { executor: 'constant-vus', vus, duration: __ENV.WP16_LOAD_DURATION || '30s' } },
  setupTimeout: '5m',
  discardResponseBodies: true,
  summaryTrendStats: ['min', 'med', 'p(95)', 'p(99)', 'max'],
  thresholds,
};

http.setResponseCallback(http.expectedStatuses(200));

export function setup() {
  const tokens = [];
  const payload = JSON.stringify({ email, password: 'correct1horse' });
  const params = {
    headers: { 'Content-Type': 'application/json' },
    tags: { phase: 'setup' },
    responseType: 'text',
    redirects: 0,
    timeout: '15s',
  };
  while (tokens.length < vus) {
    const batch = Array.from({ length: Math.min(10, vus - tokens.length) }, () => ({
      method: 'POST', url: `${base}/auth/sign-in`, body: payload, params,
    }));
    for (const response of http.batch(batch)) {
      if (response.status !== 200) fail(`Synthetic sign-in returned ${response.status}`);
      const token = response.json('data.token');
      if (!token) fail('Synthetic sign-in response had no session token');
      tokens.push(token);
    }
  }
  return tokens;
}

export default function (tokens) {
  if (vu.iterationInScenario === 0) sleep((vu.idInTest - 1) / 100);
  const headers = { Authorization: `Bearer ${tokens[vu.idInTest - 1]}`, 'Content-Type': 'application/json' };
  for (const { name, method, path } of operations) {
    const body = method === 'PATCH' ? JSON.stringify({ tenantId, mode: 'manage' }) : null;
    const started = Date.now();
    http.request(method, `${base}${path}`, body, { headers, tags: { name, phase: 'load' }, timeout: '15s', redirects: 0 });
    latency.add(Date.now() - started, { name });
  }
  sleep(1 + (vu.idInTest % 17) / 17);
}

export function handleSummary(data) {
  return { [summaryPath]: JSON.stringify(data, null, 2) };
}

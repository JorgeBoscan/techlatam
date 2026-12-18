// Load test of the local stack: `make load`. Reads docs/LOAD.md for what it proves.
// Throughput scenarios run one after the other (clean latency); the limit scenarios run last, one client each,
// just past each limit. A threshold failure makes k6, and so make, exit non-zero.
import { check, fail } from 'k6';
import exec from 'k6/execution';
import http from 'k6/http';
import { Counter, Rate } from 'k6/metrics';
import { ADMIN_BEARER, API, USER_BEARER, api, json, mcpCall, shaped429, totp } from './lib.js';

// The limits the server runs with; the volume of each limit scenario is its limit + 5.
const num = (name, dflt) => parseInt(__ENV[name] || dflt, 10);
const SUGGEST_PER_MIN = num('ADMIN_SUGGEST_PER_MINUTE', 30);
const ADDED_PER_DAY = num('ADDED_JOBS_DAILY_LIMIT', 10);
const OAUTH_PER_HOUR = num('OAUTH_REGISTRATIONS_PER_HOUR', 100);
const PENDING = __ENV.ENABLE_PENDING_LIMITS === '1';

// p95 bounds in ms: at least 3x the p95 measured on the local stack (docs/LOAD.md), so a slow laptop never flakes.
const P95_PUBLIC_MS = 50;
const P95_MCP_MS = 250;

const okPublic = new Rate('ok_public_reads');
const okMcp = new Rate('ok_mcp_list_new_jobs');
const got429 = {
  limit_admin_suggest: new Counter('shaped_429_admin_suggest'),
  limit_added_jobs_daily: new Counter('shaped_429_added_jobs_daily'),
  limit_oauth_register: new Counter('shaped_429_oauth_register'),
  pending_per_token_mcp: new Counter('shaped_429_per_token_mcp'),
  pending_per_user_api: new Counter('shaped_429_per_user_api'),
};

const limitScenario = (iterations, exec, startTime = '65s') => ({
  executor: 'shared-iterations',
  vus: 1,
  iterations,
  maxDuration: '70s',
  startTime,
  exec,
});
const rate = (rps, startTime, exec) => ({
  executor: 'constant-arrival-rate',
  rate: rps,
  timeUnit: '1s',
  duration: '30s',
  preAllocatedVUs: 10,
  maxVUs: 50,
  startTime,
  exec,
});

const scenarios = {
  public_reads: rate(50, '0s', 'publicReads'),
  mcp_list_new_jobs: rate(10, '32s', 'mcpListNewJobs'),
  limit_admin_suggest: limitScenario(SUGGEST_PER_MIN + 5, 'limitAdminSuggest'),
  limit_added_jobs_daily: limitScenario(ADDED_PER_DAY + 5, 'limitAddedJobs'),
  limit_oauth_register: limitScenario(OAUTH_PER_HOUR + 5, 'limitOauthRegister'),
};
const thresholds = {
  'http_req_duration{scenario:public_reads}': [`p(95)<${P95_PUBLIC_MS}`],
  'http_reqs{scenario:public_reads}': ['count>0'],
  ok_public_reads: ['rate>0.99'],
  'http_req_duration{scenario:mcp_list_new_jobs}': [`p(95)<${P95_MCP_MS}`],
  'http_reqs{scenario:mcp_list_new_jobs}': ['count>0'],
  ok_mcp_list_new_jobs: ['rate>0.99'],
};
for (const name of ['limit_admin_suggest', 'limit_added_jobs_daily', 'limit_oauth_register']) {
  thresholds[`checks{scenario:${name}}`] = ['rate==1'];
  thresholds[`shaped_429_${name.replace('limit_', '')}`] = ['count>0'];
}
if (PENDING) {
  scenarios.pending_per_token_mcp = limitScenario(200, 'pendingPerTokenMcp', '70s');
  scenarios.pending_per_user_api = limitScenario(300, 'pendingPerUserApi', '70s');
  thresholds.shaped_429_per_token_mcp = ['count>0'];
  thresholds.shaped_429_per_user_api = ['count>0'];
}

export const options = { scenarios, thresholds, summaryTrendStats: ['avg', 'med', 'p(95)', 'max'] };

// Makes dev-admin's second factor verified for this session. A factor confirmed by an earlier run is already
// verified for 12 hours; after that its secret is gone (it is shown once), so the run can only stop and say how to reset.
function verifyAdmin() {
  const state = (json(api('GET', '/v1/me', ADMIN_BEARER)) || {}).admin_second_factor?.state;
  if (state === 'verified') return;
  if (state !== 'none' && state !== 'pending') {
    fail(`admin second factor is "${state}": reset it, see docs/LOAD.md "Reset the admin second factor"`);
  }
  const enrol = api('POST', '/v1/admin/second-factor/enrol', ADMIN_BEARER);
  const secret = enrol.status === 200 ? json(enrol).secret : null;
  if (!secret) fail(`second-factor enrol answered ${enrol.status}`);
  const confirm = api('POST', '/v1/admin/second-factor/confirm', ADMIN_BEARER, { code: totp(secret) });
  if (confirm.status !== 204) fail(`second-factor confirm answered ${confirm.status}`);
}

export function setup() {
  if (!PENDING) {
    console.log('pending_per_token_mcp, pending_per_user_api: skipped, per-token / per-user rate limits not built; see docs/LOAD.md');
  }
  const created = api('POST', '/v1/me/tokens', USER_BEARER, { name: `k6-load-${Date.now()}` });
  if (created.status !== 201) fail(`creating the personal token answered ${created.status}`);
  const { id: tokenId, token } = json(created);

  const profile = {
    schema: 'profile.v1',
    target_titles: ['Backend Engineer'],
    skills: [{ name: 'Go', years: 5 }],
    languages: [{ code: 'en', level: 'C1' }],
    work_modes: ['remote'],
    location: { country: 'AR' },
  };
  if (!mcpCall(token, 'set_profile', profile).ok) fail('MCP set_profile failed');
  verifyAdmin();
  return { token, tokenId };
}

// The API has no owner route to delete added jobs, so they stay (at most 10 a day). Only the token is revoked.
export function teardown(data) {
  api('DELETE', `/v1/me/tokens/${data.tokenId}`, USER_BEARER);
}

export function publicReads() {
  const paths = ['/healthz', '/.well-known/oauth-authorization-server'];
  const res = http.get(API + paths[iter() % 2]);
  okPublic.add(check(res, { 'public read is 200': (r) => r.status === 200 }));
}

export function mcpListNewJobs(data) {
  okMcp.add(mcpCall(data.token, 'list_new_jobs', { limit: 10 }).ok);
}

// One request that must be a 200/201 or the route's designed 429; a 429 in any other shape fails the check.
function limited(name, res, shape, okStatus) {
  const shaped = shape(res);
  if (shaped) got429[name].add(1);
  check(res, { [`${name}: ${okStatus} or the designed 429`]: (r) => r.status === okStatus || shaped });
}

export function limitAdminSuggest() {
  limited('limit_admin_suggest', api('GET', '/v1/admin/users/suggest?q=ex', ADMIN_BEARER), shaped429.adminSuggest, 200);
}

export function limitAddedJobs() {
  const n = `${Date.now()}-${iter()}`;
  const body = { url: `https://example.com/k6-load/${n}`, company: 'k6 load', title: `Load test ${n}` };
  limited('limit_added_jobs_daily', api('POST', '/v1/me/added-jobs', USER_BEARER, body), shaped429.addedJobs, 201);
}

export function limitOauthRegister() {
  const body = {
    client_name: 'k6 load',
    redirect_uris: ['https://example.com/k6-load/callback'],
    token_endpoint_auth_method: 'none',
    grant_types: ['authorization_code'],
    response_types: ['code'],
  };
  const res = http.post(`${API}/v1/oauth/register`, JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
  limited('limit_oauth_register', res, shaped429.oauthRegister, 201);
}

// Not built yet: these expect a 429 with Retry-After and fail until the limits mission builds the limits.
export function pendingPerTokenMcp(data) {
  const res = mcpCall(data.token, 'list_new_jobs', { limit: 1 }).res;
  if (shaped429.pending(res)) got429.pending_per_token_mcp.add(1);
}

export function pendingPerUserApi() {
  if (shaped429.pending(api('GET', '/v1/me', USER_BEARER))) got429.pending_per_user_api.add(1);
}

function iter() {
  return exec.scenario.iterationInTest;
}

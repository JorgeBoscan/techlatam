// Load test of the local stack: `make load`. Reads docs/LOAD.md for what it proves.
// Throughput scenarios run one after the other (clean latency); the limit scenarios run last, one client each,
// just past each limit. A threshold failure makes k6, and so make, exit non-zero.
import { check, fail, sleep } from 'k6';
import exec from 'k6/execution';
import http from 'k6/http';
import { Counter, Rate } from 'k6/metrics';
import { ADMIN_BEARER, API, MCP, USER_BEARER, api, json, mcpCall, shaped429, totp } from './lib.js';

// The limits the server runs with; the volume of each limit scenario is its limit + 5.
const num = (name, dflt) => parseInt(__ENV[name] || dflt, 10);
const SUGGEST_PER_MIN = num('ADMIN_SUGGEST_PER_MINUTE', 30);
const ADDED_PER_DAY = num('ADDED_JOBS_DAILY_LIMIT', 10);
const OAUTH_PER_HOUR = num('OAUTH_REGISTRATIONS_PER_HOUR', 100);
// The limits the MCP server runs with, to size the token pool of the throughput scenario (see POOL below).
const MCP_CALLS_PER_HOUR = num('MCP_CALLS_PER_HOUR', 60);
const MCP_JOBS_PER_DAY = num('MCP_JOBS_PER_DAY', 500);

// p95 bounds in ms: at least 3x the p95 measured on the local stack (docs/LOAD.md), so a slow laptop never flakes.
const P95_PUBLIC_MS = 50;
const P95_MCP_MS = 250;

const okPublic = new Rate('ok_public_reads');
const okMcp = new Rate('ok_mcp_list_new_jobs');
const got429 = {
  limit_admin_suggest: new Counter('shaped_429_admin_suggest'),
  limit_added_jobs_daily: new Counter('shaped_429_added_jobs_daily'),
  limit_oauth_register: new Counter('shaped_429_oauth_register'),
  per_token_mcp: new Counter('shaped_429_per_token_mcp'),
  per_user_api: new Counter('shaped_429_per_user_api'),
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

// The throughput scenario spreads its calls over a pool of personal tokens, so it measures speed and never meets the
// per-token limits. It sends MCP_RPS x MCP_SECONDS = 300 calls of list_new_jobs with limit MCP_LIST_LIMIT, so at most
// 300 x 10 = 3000 jobs. A token may make MCP_CALLS_PER_HOUR calls and return MCP_JOBS_PER_DAY jobs; the pool uses half
// of each, so it needs ceil(max(300 / (60 / 2), 3000 / (500 / 2))) = 12 tokens with the defaults.
const MCP_RPS = 10;
const MCP_SECONDS = 30;
const MCP_LIST_LIMIT = 10;
const POOL = Math.max(
  2, // the setup probe needs two tokens
  Math.ceil(
    Math.max(
      (MCP_RPS * MCP_SECONDS) / (MCP_CALLS_PER_HOUR / 2),
      (MCP_RPS * MCP_SECONDS * MCP_LIST_LIMIT) / (MCP_JOBS_PER_DAY / 2),
    ),
  ),
);
// The two per-caller limit scenarios send a fixed volume that is well past the defaults (60 calls an hour, 120 calls a
// minute): they fail when the server runs with a limit at or above it.
const PER_TOKEN_MCP_CALLS = 200;
const PER_USER_API_CALLS = 300;

const scenarios = {
  public_reads: rate(50, '0s', 'publicReads'),
  mcp_list_new_jobs: rate(MCP_RPS, '32s', 'mcpListNewJobs'),
  limit_admin_suggest: limitScenario(SUGGEST_PER_MIN + 5, 'limitAdminSuggest'),
  limit_added_jobs_daily: limitScenario(ADDED_PER_DAY + 5, 'limitAddedJobs'),
  limit_oauth_register: limitScenario(OAUTH_PER_HOUR + 5, 'limitOauthRegister'),
  // The MCP token has its own counters, so it runs with the others. The API user is dev-user, whom limit_added_jobs_daily
  // also calls as: it starts after that one is done, or its calls would meet the per-minute limit.
  per_token_mcp: limitScenario(PER_TOKEN_MCP_CALLS, 'perTokenMcp'),
  per_user_api: limitScenario(PER_USER_API_CALLS, 'perUserApi', '80s'),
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
for (const name of ['per_token_mcp', 'per_user_api']) {
  thresholds[`checks{scenario:${name}}`] = ['rate==1'];
  thresholds[`shaped_429_${name}`] = ['count>0'];
}

export const options = {
  scenarios,
  thresholds,
  summaryTrendStats: ['avg', 'med', 'p(95)', 'max'],
  // Setup and teardown may wait out dev-user's API minute, which per_user_api uses up.
  setupTimeout: '120s',
  teardownTimeout: '120s',
};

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

// An API call as dev-user that waits out the per-minute limit instead of failing on it: per_user_api uses the whole
// minute up, so a run that follows one (or the teardown of this one) can meet a 429 here.
function apiWaiting(method, path, body) {
  let res;
  for (let i = 0; i < 3; i++) {
    res = api(method, path, USER_BEARER, body);
    if (res.status !== 429) return res;
    sleep(Math.max(1, parseInt(res.headers['Retry-After'] || '1', 10)));
  }
  return res;
}

function createToken(name) {
  const created = apiWaiting('POST', '/v1/me/tokens', { name });
  if (created.status !== 201) fail(`creating a personal token answered ${created.status}`);
  const { id, token } = json(created);
  return { id, token };
}

// The pool belongs to one user, so the MCP server's per-user limits (MCP_CALLS_PER_HOUR_PER_USER, MCP_JOBS_PER_DAY_PER_USER)
// must be raised above the run's volume. Before any scenario, send one more call than the per-token hourly limit
// (MCP_CALLS_PER_HOUR + 1, 61 with the defaults) over the first two pool tokens, so neither token reaches its own limit;
// a server still at the default per-user limits answers the rate_limited tool error, and the run stops here, not
// halfway through the throughput scenario. ponytail: a partial raise (above this count, below the run's volume) is not
// caught; compare the printed limits with the volume in docs/LOAD.md if the throughput scenario fails anyway.
function probePerUserLimits(pool) {
  for (let i = 0; i <= MCP_CALLS_PER_HOUR; i++) {
    const call = mcpCall(pool[i % 2].token, 'list_new_jobs', { limit: 1 });
    if (shaped429.mcpRateLimited(call)) {
      fail(
        'the MCP server still has its default per-user limits: raise them and start again with ' +
          '`make run-mcp MCP_CALLS_PER_HOUR_PER_USER=100000 MCP_JOBS_PER_DAY_PER_USER=1000000` (docs/LOAD.md, step 3)',
      );
    }
    // Any other tool error (no profile yet, before set_profile) is fine: only the limiter's answer matters here.
    if (call.res.status !== 200) fail(`the MCP probe call answered ${call.res.status}: is the MCP server up at ${MCP}?`);
  }
}

export function setup() {
  const stamp = Date.now();
  // pool: the throughput scenario's tokens; limit: the one per_token_mcp spends.
  const pool = Array.from({ length: POOL }, (_, i) => createToken(`k6-load-${stamp}-${i}`));
  const limit = createToken(`k6-load-${stamp}-limit`);
  probePerUserLimits(pool);
  const { token } = pool[0];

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
  return { pool: pool.map((t) => t.token), limitToken: limit.token, tokenIds: [...pool, limit].map((t) => t.id) };
}

// The API has no owner route to delete added jobs, so they stay (at most 10 a day). Only the tokens are revoked.
export function teardown(data) {
  for (const id of data.tokenIds) apiWaiting('DELETE', `/v1/me/tokens/${id}`);
}

export function publicReads() {
  const paths = ['/healthz', '/.well-known/oauth-authorization-server'];
  const res = http.get(API + paths[iter() % 2]);
  okPublic.add(check(res, { 'public read is 200': (r) => r.status === 200 }));
}

export function mcpListNewJobs(data) {
  okMcp.add(mcpCall(data.pool[iter() % data.pool.length], 'list_new_jobs', { limit: MCP_LIST_LIMIT }).ok);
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

// MCP_CALLS_PER_HOUR: one token over its calls gets the rate_limited tool error (a 200 whose result is an error); a call
// that is neither an answer nor that error fails a check.
export function perTokenMcp(data) {
  const call = mcpCall(data.limitToken, 'list_new_jobs', { limit: 1 });
  const shaped = shaped429.mcpRateLimited(call);
  if (shaped) got429.per_token_mcp.add(1);
  check(call, { 'per_token_mcp: an answer or the designed rate_limited tool error': (c) => c.ok || shaped });
}

// API_CALLS_PER_MINUTE: one user over its calls gets 429 rate_limited with Retry-After.
export function perUserApi() {
  limited('per_user_api', api('GET', '/v1/me', USER_BEARER), shaped429.apiRateLimited, 200);
}

function iter() {
  return exec.scenario.iterationInTest;
}

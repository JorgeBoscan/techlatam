// Helpers for main.js: auth headers, the MCP call, TOTP, and what a correctly shaped 429 looks like.
// Nothing here prints a token, a secret or a response body that could hold one.
import crypto from 'k6/crypto';
import http from 'k6/http';

export const API = (__ENV.API_URL || 'http://host.docker.internal:8340').replace(/\/$/, '');
export const MCP = __ENV.MCP_URL || 'http://host.docker.internal:8341/mcp';
export const USER_BEARER = __ENV.USER_BEARER || 'dev-user';
export const ADMIN_BEARER = __ENV.ADMIN_BEARER || 'dev-admin';

// The local MCP server refuses any Host but localhost (DNS-rebinding check), and the container reaches it as
// host.docker.internal, so only then do MCP requests name localhost. A deployed MCP server gets its own Host.
const MCP_HEADERS = MCP.includes('host.docker.internal') ? { Host: 'localhost' } : {};

export function api(method, path, bearer, body, tags) {
  const headers = { Authorization: `Bearer ${bearer}`, 'Content-Type': 'application/json' };
  return http.request(method, API + path, body === undefined ? null : JSON.stringify(body), { headers, tags });
}

export function json(res) {
  try {
    return res.json();
  } catch (_) {
    return null;
  }
}

// mcpCall sends one tools/call. The server answers JSON here, but a Streamable HTTP server may answer one SSE
// "data:" event instead, so both are read. ok is false for a non-200, an unreadable body, a JSON-RPC error or
// result.isError.
export function mcpCall(token, name, args) {
  const res = http.post(
    MCP,
    JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } }),
    {
      headers: {
        Authorization: `Bearer ${token}`,
        'Content-Type': 'application/json',
        Accept: 'application/json, text/event-stream',
        'MCP-Protocol-Version': '2025-11-25',
        ...MCP_HEADERS,
      },
    },
  );
  let text = res.body || '';
  if (!text.trimStart().startsWith('{')) {
    const data = text.split('\n').filter((l) => l.startsWith('data:'));
    text = data.length ? data[data.length - 1].slice(5).trim() : '';
  }
  let msg = null;
  try {
    msg = JSON.parse(text);
  } catch (_) {
    // stays null: not ok
  }
  const ok = res.status === 200 && msg !== null && !msg.error && !!msg.result && msg.result.isError !== true;
  return { res, ok, msg };
}

const B32 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';

function b32decode(s) {
  const out = [];
  let bits = 0;
  let val = 0;
  for (const c of s.replace(/=+$/, '').toUpperCase()) {
    val = ((val << 5) | B32.indexOf(c)) & 0xfff;
    bits += 5;
    if (bits >= 8) {
      out.push((val >>> (bits - 8)) & 255);
      bits -= 8;
    }
  }
  return new Uint8Array(out).buffer;
}

// totp is RFC 6238: HMAC-SHA1, 30 s step, 6 digits.
export function totp(secretB32) {
  const msg = new Uint8Array(8);
  let step = Math.floor(Date.now() / 30000);
  for (let i = 7; i >= 0; i--) {
    msg[i] = step & 255;
    step = Math.floor(step / 256);
  }
  const h = new Uint8Array(crypto.hmac('sha1', b32decode(secretB32), msg.buffer, 'binary'));
  const o = h[19] & 15;
  const n = ((h[o] & 0x7f) << 24) | (h[o + 1] << 16) | (h[o + 2] << 8) | h[o + 3];
  return String(n % 1000000).padStart(6, '0');
}

// The designed 429 per route (api/openapi.yaml). A 429 that fails its test is a failed check, never a counted 429.
function retryAfterOK(res) {
  const v = res.headers['Retry-After'];
  return /^[0-9]+$/.test(v || '') && parseInt(v, 10) >= 1;
}

export const shaped429 = {
  // GET /v1/admin/users/suggest: error.code rate_limited and an integer Retry-After >= 1.
  adminSuggest: (res) => res.status === 429 && (json(res) || {}).error?.code === 'rate_limited' && retryAfterOK(res),
  // POST /v1/me/added-jobs: the daily one carries error.next_allowed_at; no Retry-After by design.
  addedJobs: (res) => {
    const e = (json(res) || {}).error || {};
    return (
      res.status === 429 &&
      (e.code === 'total_limit_reached' || (e.code === 'daily_limit_reached' && typeof e.next_allowed_at === 'string'))
    );
  },
  // POST /v1/oauth/register: an OAuth error body, no Retry-After by design.
  oauthRegister: (res) => res.status === 429 && (json(res) || {}).error === 'temporarily_unavailable',
  // The per-user API limit (API_CALLS_PER_MINUTE): error.code rate_limited and an integer Retry-After >= 1.
  apiRateLimited: (res) => res.status === 429 && (json(res) || {}).error?.code === 'rate_limited' && retryAfterOK(res),
  // The per-token MCP limits: no HTTP 429 here, the call is a 200 whose tool result is the rate_limited tool error
  // (text "rate_limited: ..." and the error.v1 object as structured content).
  mcpRateLimited: (call) => {
    const r = call.msg && call.msg.result;
    const text = r && r.content && r.content[0] && r.content[0].text;
    return (
      call.res.status === 200 &&
      !!r &&
      r.isError === true &&
      typeof text === 'string' &&
      text.startsWith('rate_limited: ') &&
      (r.structuredContent || {}).error?.code === 'rate_limited'
    );
  },
};

// k6 load test of the read path (feed, video, comments) against a running
// stack. Run with infra/compose/load-test.sh, which signs nothing in itself
// and passes the development password from Vault in LOOP_PASSWORD.
//
// The API limits each user to 300 requests a minute (ADR 0004) and the
// development gateway each client address to 20 a second, so this is a
// latency test at 15 requests a second spread over the seeded sample
// creators, not a capacity test; capacity needs many users and addresses
// on production-like hardware. A last scenario bursts one user past the limit
// and expects 429s.
//
// Thresholds are the proposed SLOs (open question OQ-I4 until confirmed):
// reads p95 < 300 ms and p99 < 800 ms, under 1% errors.
import http from "k6/http";
import { check, sleep } from "k6";

const BASE = __ENV.LOOP_BASE_URL || "http://localhost:8080";
const USERS = ["creator", "maya.okafor", "leo.martins", "ana.silva", "kenji.watanabe"];

export const options = {
  setupTimeout: "180s",
  scenarios: {
    reads: { executor: "constant-arrival-rate", rate: 15, timeUnit: "1s", duration: __ENV.LOOP_DURATION || "60s",
      preAllocatedVUs: 20, maxVUs: 50, exec: "reads" },
    limit: { executor: "shared-iterations", vus: 5, iterations: 400, startTime: __ENV.LOOP_DURATION || "60s",
      exec: "burst", maxDuration: "60s" },
  },
  summaryTrendStats: ["avg", "min", "med", "max", "p(90)", "p(95)", "p(99)"],
  thresholds: {
    "http_req_duration{scenario:reads}": ["p(95)<300", "p(99)<800"],
    "http_req_failed{scenario:reads}": ["rate<0.01"],
    "checks{scenario:limit}": ["rate>0.99"],
  },
};

export function setup() {
  const tokens = USERS.map((u) => {
    const r = http.post(`${BASE}/auth/realms/loop/protocol/openid-connect/token`,
      { grant_type: "password", client_id: "loop-dev-cli", username: u, password: __ENV.LOOP_PASSWORD });
    if (r.status !== 200) throw new Error(`sign in as ${u}: ${r.status}`);
    return r.json("access_token");
  });
  // Steps that ran just before (the ZAP scan signs in as creator) can leave
  // a user at the per-user limit; wait out the window so the read scenario
  // starts with every user's full budget.
  let feed;
  for (let i = 0; i < 3; i++) {
    feed = http.get(`${BASE}/v1/feed?limit=20`, { headers: { Authorization: `Bearer ${tokens[0]}` } });
    if (feed.status !== 429) break;
    sleep(Number(feed.headers["Retry-After"]) || 60);
  }
  if (feed.status !== 200) throw new Error(`GET /v1/feed: ${feed.status}`);
  const ids = feed.json("items").map((v) => v.id);
  if (ids.length === 0) throw new Error("no published videos: run infra/compose/seed.sh first");
  return { tokens, ids };
}

export function reads(data) {
  // Not creator (tokens[0]): the ZAP scan that runs just before signs in as
  // creator and can leave little of that user's per-minute budget, which
  // turned reads into 429s. Four users at 15 r/s is 225 a minute each.
  const i = 1 + ((__VU + __ITER) % (data.tokens.length - 1));
  const h = { headers: { Authorization: `Bearer ${data.tokens[i]}` } };
  const id = data.ids[__ITER % data.ids.length];
  const n = (__VU * 7 + __ITER) % 3;
  const r =
    n === 0 ? http.get(`${BASE}/v1/feed?limit=10`, Object.assign({ tags: { name: "GET /v1/feed" } }, h))
    : n === 1 ? http.get(`${BASE}/v1/videos/${id}`, Object.assign({ tags: { name: "GET /v1/videos/{id}" } }, h))
    : http.get(`${BASE}/v1/videos/${id}/comments?limit=20`, Object.assign({ tags: { name: "GET /v1/videos/{id}/comments" } }, h));
  check(r, { "read ok": (x) => x.status === 200 });
}

// One user (kenji.watanabe) sends 400 requests at once: everything past the
// limit must be a 429 problem, never a 5xx.
export function burst(data) {
  const r = http.get(`${BASE}/v1/feed?limit=1`, { headers: { Authorization: `Bearer ${data.tokens[4]}` }, tags: { name: "burst" },
    responseCallback: http.expectedStatuses(200, 429) });
  check(r, { "200 or 429": (x) => x.status === 200 || x.status === 429 });
}

export function handleSummary(data) {
  const m = data.metrics;
  const reads = m["http_req_duration{scenario:reads}"];
  const out = {
    reads_p95_ms: reads ? reads.values["p(95)"] : null,
    reads_p99_ms: reads ? reads.values["p(99)"] : null,
    reads_failed_rate: m["http_req_failed{scenario:reads}"]?.values.rate ?? null,
    requests: m.http_reqs.values.count,
    rps: m.http_reqs.values.rate,
  };
  return { stdout: JSON.stringify(out, null, 2) + "\n", "/out/summary.json": JSON.stringify(data, null, 2) };
}

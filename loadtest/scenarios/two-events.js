import http from "k6/http";
import { check, fail, sleep } from "k6";
import exec from "k6/execution";
import { Counter } from "k6/metrics";
import { API, json, num, summary } from "../lib/common.js";
import { adminCookie, buy, createWarEvent, currentUser, eventStats, join, record, requireUsers, viewEvent } from "../lib/war.js";

const VUS = num("VUS", 4000);
const TICKETS = num("TICKETS", 400);
const OPEN_IN = num("OPEN_IN", 90);
const ARRIVAL = num("ARRIVAL", 60);
const ADMISSION_RATE = num("ADMISSION_RATE", 200);
const WAIT_LIMIT = num("WAIT_LIMIT", 15 * 60);

requireUsers(VUS);

const leaks = new Counter("two_events_queue_leaks");

function tagged(metric, tag) {
  return metric.endsWith("}") ? `${metric.slice(0, -1)},event:${tag}}` : `${metric}{event:${tag}}`;
}

const perEvent = (metric, rule) => ({ [tagged(metric, "a")]: [rule], [tagged(metric, "b")]: [rule] });

export const options = {
  setupTimeout: "2m",
  teardownTimeout: "2m",
  scenarios: {
    two_events: {
      executor: "per-vu-iterations",
      vus: VUS,
      iterations: 1,
      maxDuration: `${OPEN_IN + WAIT_LIMIT + 120}s`,
      gracefulStop: "30s",
    },
  },
  thresholds: Object.assign(
    {
      two_events_queue_leaks: ["count==0"],
      war_server_errors: ["rate<0.01"],
      checks: ["rate>0.99"],
    },
    perEvent("http_req_duration{name:queue_status}", "p(95)<200"),
    perEvent("war_paid", "count>0"),
  ),
};

export function setup() {
  const token = adminCookie();
  const make = (name) =>
    createWarEvent(token, {
      name,
      categories: [{ name: "Festival", price: 350000, quota: TICKETS }],
      opensIn: OPEN_IN,
      admissionRate: ADMISSION_RATE,
    });
  const a = make("Two Events A");
  const b = make("Two Events B");
  console.log(`two wars at once: ${a.slug} and ${b.slug}, ${TICKETS} tickets each, ${VUS} buyers split between them`);
  return { a, b };
}

export default function ({ a, b }) {
  const user = currentUser();
  const mine = exec.vu.idInTest % 2 === 1 ? "a" : "b";
  const event = mine === "a" ? a : b;
  const other = mine === "a" ? b : a;
  exec.vu.tags.event = mine;

  sleep(Math.random() * ARRIVAL);
  viewEvent(event.slug);
  if (!join(user, event.id)) {
    return;
  }
  checkIsolation(user, other);
  buy(user, event, {
    quantity: 1,
    payRatio: 1,
    deadline: event.opensAt + WAIT_LIMIT * 1000,
    payDelay: () => 1 + Math.random() * 9,
  });

  checkIsolation(user, other);
}

function checkIsolation(user, other) {
  const res = record(
    http.get(`${API}/queue/${other.id}/status`, {
      headers: { Cookie: `access_token=${user.token}` },
      tags: { name: "other_queue_status" },
      responseCallback: http.expectedStatuses(200, 404),
    }),
  );
  const body = json(res) || {};
  const isolated = (res.status === 404 && body.code === "not_in_queue") || (res.status === 200 && body.state === "sold_out");
  if (!isolated) {
    leaks.add(1);
    console.error(`${user.email} shows up in ${other.slug}'s queue: ${res.status} ${res.body}`);
  }
  check(isolated, { "not in the other event's queue": (ok) => ok });
}

export function teardown({ a, b }) {
  const token = adminCookie();
  const results = [a, b].map((event) => ({ event, stats: eventStats(token, event.id) }));
  for (const { event, stats } of results) {
    console.log(`result for ${event.slug}: ${JSON.stringify(stats.totals)} orders ${JSON.stringify(stats.orders)}`);
  }
  const ok = check(results, {
    "no overselling in either event": (rs) => rs.every(({ stats }) => stats.categories.every((c) => c.sold <= c.quota)),
    "each event sold only its own stock": (rs) => rs.every(({ stats }) => stats.totals.quota === TICKETS),
  });
  if (!ok) {
    fail(`two-events check failed: ${JSON.stringify(results.map((r) => r.stats))}`);
  }
}

export const handleSummary = summary("two-events");

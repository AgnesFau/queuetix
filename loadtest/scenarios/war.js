import { check, fail, sleep } from "k6";
import { num, summary } from "../lib/common.js";
import { adminCookie, buy, createWarEvent, currentUser, eventStats, join, requireUsers, viewEvent } from "../lib/war.js";

const VUS = num("VUS", 10000);
const TICKETS = num("TICKETS", 1000);
const QUANTITY = num("QUANTITY", 1);
const OPEN_IN = num("OPEN_IN", 120);
const ARRIVAL = num("ARRIVAL", 90);
const ADMISSION_RATE = num("ADMISSION_RATE", 200);
const PAY_RATIO = num("PAY_RATIO", 1);
const WAIT_LIMIT = num("WAIT_LIMIT", 20 * 60);

requireUsers(VUS);

export const options = {
  setupTimeout: "2m",
  teardownTimeout: "2m",
  scenarios: {
    war: {
      executor: "per-vu-iterations",
      vus: VUS,
      iterations: 1,
      maxDuration: `${OPEN_IN + WAIT_LIMIT + 120}s`,
      gracefulStop: "30s",
    },
  },
  thresholds: {
    "http_req_duration{name:queue_status}": ["p(95)<200"],
    "http_req_duration{name:order_create}": ["p(95)<500"],
    war_server_errors: ["rate<0.01"],
    war_rate_limited: ["count==0"],
    checks: ["rate>0.99"],
  },
};

export function setup() {
  const token = adminCookie();
  const event = createWarEvent(token, {
    name: "War Test",
    categories: [{ name: "Festival", price: 500000, quota: TICKETS }],
    opensIn: OPEN_IN,
    admissionRate: ADMISSION_RATE,
  });
  console.log(`war event ${event.slug} (${event.id}): ${TICKETS} tickets, ${VUS} buyers, opens in ${OPEN_IN}s`);
  return { event };
}

export default function ({ event }) {
  const user = currentUser();
  sleep(Math.random() * ARRIVAL);
  viewEvent(event.slug);
  if (!join(user, event.id)) {
    return;
  }
  buy(user, event, {
    quantity: QUANTITY,
    payRatio: PAY_RATIO,
    deadline: event.opensAt + WAIT_LIMIT * 1000,
    payDelay: () => 1 + Math.random() * 9,
  });
}

export function teardown({ event }) {
  const stats = eventStats(adminCookie(), event.id);
  console.log(`result for ${event.slug}: ${JSON.stringify(stats.totals)} orders ${JSON.stringify(stats.orders)}`);
  const ok = check(stats, {
    "no overselling": (s) => s.categories.every((c) => c.sold <= c.quota),
  });
  if (!ok) {
    fail(`overselling in ${event.slug}: ${JSON.stringify(stats.categories)}`);
  }
}

export const handleSummary = summary("war");

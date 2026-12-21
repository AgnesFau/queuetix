import { check, fail, sleep } from "k6";
import exec from "k6/execution";
import { Counter } from "k6/metrics";
import { json, num, summary } from "../lib/common.js";
import {
  adminCookie,
  buy,
  createOrder,
  createWarEvent,
  currentUser,
  eventStats,
  getOrder,
  join,
  metrics,
  requireUsers,
  waitForAdmission,
} from "../lib/war.js";

const TICKETS = num("TICKETS", 200);
const LATE = num("LATE", TICKETS);
const OPEN_IN = num("OPEN_IN", 30);
const LATE_AFTER = num("LATE_AFTER", 30);
const ADMISSION_RATE = num("ADMISSION_RATE", 200);
const HOLD = num("HOLD", 600);
const VUS = TICKETS + LATE;

requireUsers(VUS);

const pausedSeen = new Counter("no_pay_paused_seen");
const expiredOrders = new Counter("no_pay_expired_orders");
const lateBuyers = new Counter("no_pay_late_buyers_paid");

export const options = {
  setupTimeout: "2m",
  teardownTimeout: "2m",
  scenarios: {
    no_pay: {
      executor: "per-vu-iterations",
      vus: VUS,
      iterations: 1,
      maxDuration: `${OPEN_IN + HOLD + 600}s`,
    },
  },
  thresholds: {
    no_pay_paused_seen: ["count>0"],
    no_pay_expired_orders: [`count==${TICKETS}`],
    no_pay_late_buyers_paid: [`count==${Math.min(LATE, TICKETS)}`],
    war_server_errors: ["rate<0.01"],
    checks: ["rate>0.99"],
  },
};

export function setup() {
  const event = createWarEvent(adminCookie(), {
    name: "No Pay Test",
    categories: [{ name: "Festival", price: 400000, quota: TICKETS }],
    opensIn: OPEN_IN,
    admissionRate: ADMISSION_RATE,
  });
  console.log(`no-pay event ${event.slug}: ${TICKETS} buyers hold every ticket and never pay; ${LATE} more arrive ${LATE_AFTER}s after the opening`);
  return { event };
}

function abandon(user, event) {
  sleep(Math.random() * (OPEN_IN - 5));
  if (!join(user, event.id)) {
    return;
  }
  const token = waitForAdmission(user, event.id, event.opensAt + 120 * 1000);
  if (!check(token, { "early buyer admitted": (t) => !!t })) {
    return;
  }
  const res = createOrder(user, event.id, [{ category_id: event.categories[0].id, quantity: 1 }], token);
  if (!check(res, { "early buyer got a hold": (r) => r.status === 201 })) {
    return;
  }
  const order = json(res);
  metrics.abandoned.add(1);
  sleep(Math.max(0, (new Date(order.expires_at).getTime() - Date.now()) / 1000) + 30);
  const expired = getOrder(user, order.id).status === "EXPIRED";
  if (expired) {
    expiredOrders.add(1);
  }
  check(expired, { "unpaid order expired": (e) => e });
}

function arriveLate(user, event) {
  sleep(Math.max(0, (event.opensAt - Date.now()) / 1000) + LATE_AFTER + Math.random() * 10);
  if (!join(user, event.id)) {
    return;
  }
  let paused = false;
  const result = buy(user, event, {
    quantity: 1,
    payRatio: 1,
    deadline: event.opensAt + (HOLD + 300) * 1000,
    payDelay: () => 1 + Math.random() * 4,
    onState: (state) => {
      if (state === "paused" && !paused) {
        paused = true;
        pausedSeen.add(1);
      }
    },
  });
  if (result === "paid") {
    lateBuyers.add(1);
  }
}

export default function ({ event }) {
  const user = currentUser();
  if (exec.vu.idInTest <= TICKETS) {
    abandon(user, event);
  } else {
    arriveLate(user, event);
  }
}

export function teardown({ event }) {
  const stats = eventStats(adminCookie(), event.id);
  console.log(`result for ${event.slug}: ${JSON.stringify(stats.totals)} orders ${JSON.stringify(stats.orders)} queue ${JSON.stringify(stats.queue)}`);
  const ok = check(stats, {
    "no overselling": (s) => s.categories.every((c) => c.sold <= c.quota),
    "no hold left": (s) => s.totals.pending === 0 && s.queue.holds_active === 0,
    "live stock matches postgres": (s) => s.categories.every((c) => c.available === c.quota - c.sold),
  });
  if (!ok) {
    fail(`stock did not come back cleanly for ${event.slug}: ${JSON.stringify(stats)}`);
  }
}

export const handleSummary = summary("no-pay");

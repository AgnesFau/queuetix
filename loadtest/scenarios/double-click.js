import http from "k6/http";
import { check, sleep } from "k6";
import exec from "k6/execution";
import { Counter } from "k6/metrics";
import { json, num, summary } from "../lib/common.js";
import {
  adminCookie,
  createWarEvent,
  currentUser,
  join,
  myOrders,
  orderRequest,
  record,
  requireUsers,
  uuid,
  waitForAdmission,
} from "../lib/war.js";

const VUS = num("VUS", 1000);
const CLICKS = num("CLICKS", 2);
const OPEN_IN = num("OPEN_IN", 30);
const ADMISSION_RATE = num("ADMISSION_RATE", 500);

requireUsers(VUS);

const duplicateOrders = new Counter("double_click_duplicate_orders");
const missingOrders = new Counter("double_click_missing_orders");
const statuses = {
  201: new Counter("double_click_201"),
  409: new Counter("double_click_409"),
};

export const options = {
  setupTimeout: "2m",
  scenarios: {
    double_click: {
      executor: "per-vu-iterations",
      vus: VUS,
      iterations: 1,
      maxDuration: `${OPEN_IN + 600}s`,
    },
  },
  thresholds: {
    double_click_duplicate_orders: ["count==0"],
    double_click_missing_orders: ["count==0"],
    war_server_errors: ["rate<0.01"],
    checks: ["rate>0.99"],
  },
};

export function setup() {
  const event = createWarEvent(adminCookie(), {
    name: "Double Click Test",
    categories: [{ name: "Festival", price: 250000, quota: VUS * 2 }],
    opensIn: OPEN_IN,
    admissionRate: ADMISSION_RATE,
  });
  console.log(`double-click event ${event.slug}: ${VUS} users, ${CLICKS} clicks each`);
  return { event };
}

export default function ({ event }) {
  const user = currentUser();
  const sameKey = exec.vu.idInTest % 2 === 0;
  sleep(Math.random() * 10);
  if (!join(user, event.id)) {
    return;
  }
  const token = waitForAdmission(user, event.id, event.opensAt + 600 * 1000);
  if (!token) {
    return;
  }
  const items = [{ category_id: event.categories[0].id, quantity: 1 }];
  const key = uuid();
  const requests = [];
  for (let i = 0; i < CLICKS; i++) {
    requests.push(orderRequest(user, event.id, items, token, sameKey ? key : uuid()));
  }
  const responses = http.batch(requests).map(record);

  const created = new Set();
  for (const res of responses) {
    if (statuses[res.status]) {
      statuses[res.status].add(1, { key: sameKey ? "same" : "different" });
    }
    if (res.status === 201) {
      created.add((json(res) || {}).id);
    }
  }
  check(responses, {
    "every click answered 201 or 409": (rs) => rs.every((r) => r.status === 201 || r.status === 409),
    "at most one distinct order from the clicks": () => created.size <= 1,
  });

  sleep(1);
  const orders = myOrders(user, event.id);
  check(orders, { "orders listed": (o) => o !== null });
  if (orders === null) {
    return;
  }
  if (orders.length > 1) {
    duplicateOrders.add(orders.length - 1);
    console.error(`user ${user.email} has ${orders.length} orders for ${event.slug}`);
  }
  if (orders.length === 0) {
    missingOrders.add(1);
  }
  check(orders, { "exactly one order": (o) => o.length === 1 });
}

export const handleSummary = summary("double-click");

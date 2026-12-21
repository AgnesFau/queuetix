import http from "k6/http";
import { check, sleep } from "k6";
import exec from "k6/execution";
import { Counter } from "k6/metrics";
import { json, num, summary } from "../lib/common.js";
import {
  adminCookie,
  createOrder,
  createWarEvent,
  currentUser,
  join,
  myTickets,
  pay,
  record,
  requireUsers,
  signedNotification,
  waitForAdmission,
  waitForStatus,
  webhook,
  webhookRequest,
} from "../lib/war.js";

const VUS = num("VUS", 1000);
const REPEAT = num("REPEAT", 3);
const QUANTITY = num("QUANTITY", 2);
const OPEN_IN = num("OPEN_IN", 30);
const ADMISSION_RATE = num("ADMISSION_RATE", 500);

requireUsers(VUS);

const duplicateTickets = new Counter("webhook_duplicate_tickets");
const missingTickets = new Counter("webhook_missing_tickets");
const paidOrders = new Counter("webhook_paid_orders");

export const options = {
  setupTimeout: "2m",
  scenarios: {
    webhook_replay: {
      executor: "per-vu-iterations",
      vus: VUS,
      iterations: 1,
      maxDuration: `${OPEN_IN + 600}s`,
    },
  },
  thresholds: {
    webhook_duplicate_tickets: ["count==0"],
    webhook_missing_tickets: ["count==0"],
    "http_req_failed{name:webhook}": ["rate==0"],
    war_server_errors: ["rate<0.01"],
    checks: ["rate>0.99"],
  },
};

export function setup() {
  const event = createWarEvent(adminCookie(), {
    name: "Webhook Replay Test",
    categories: [{ name: "Festival", price: 300000, quota: VUS * QUANTITY }],
    opensIn: OPEN_IN,
    admissionRate: ADMISSION_RATE,
  });
  console.log(`webhook-replay event ${event.slug}: ${VUS} orders, each settlement sent ${REPEAT} times`);
  return { event };
}

export default function ({ event }) {
  const user = currentUser();
  const together = exec.vu.idInTest % 2 === 0;
  sleep(Math.random() * 10);
  if (!join(user, event.id)) {
    return;
  }
  const token = waitForAdmission(user, event.id, event.opensAt + 600 * 1000);
  if (!token) {
    return;
  }
  const res = createOrder(user, event.id, [{ category_id: event.categories[0].id, quantity: QUANTITY }], token);
  if (!check(res, { "order created": (r) => r.status === 201 })) {
    return;
  }
  const order = json(res);
  check(pay(user, order.id), { "pay 200": (r) => r.status === 200 });

  const body = signedNotification(order, "settlement");
  let responses;
  if (together) {
    responses = http.batch(Array.from({ length: REPEAT }, () => webhookRequest(body))).map(record);
  } else {
    responses = [];
    for (let i = 0; i < REPEAT; i++) {
      responses.push(webhook(body));
      sleep(0.5 + Math.random());
    }
  }
  check(responses, { "every delivery answered 200": (rs) => rs.every((r) => r.status === 200) });

  if (!check(waitForStatus(user, order.id, "PAID", 10), { "order paid": (p) => p })) {
    return;
  }
  paidOrders.add(1);
  const tickets = myTickets(user);
  if (!check(tickets, { "tickets listed": (t) => t !== null })) {
    return;
  }
  const mine = tickets.filter((t) => t.order_id === order.id);
  if (mine.length > QUANTITY) {
    duplicateTickets.add(mine.length - QUANTITY);
    console.error(`order ${order.id} has ${mine.length} tickets, want ${QUANTITY}`);
  }
  if (mine.length < QUANTITY) {
    missingTickets.add(QUANTITY - mine.length);
  }
  check(mine, {
    "one ticket per seat bought": (t) => t.length === QUANTITY,
    "ticket codes unique": (t) => new Set(t.map((x) => x.code)).size === t.length,
  });
}

export const handleSummary = summary("webhook-replay");

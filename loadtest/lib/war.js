import http from "k6/http";
import crypto from "k6/crypto";
import exec from "k6/execution";
import { check, sleep } from "k6";
import { SharedArray } from "k6/data";
import { Counter, Rate, Trend } from "k6/metrics";
import { API, json, num } from "./common.js";

http.setResponseCallback(http.expectedStatuses({ min: 200, max: 399 }, 409));

export const metrics = {
  joined: new Counter("war_joined"),
  admitted: new Counter("war_admitted"),
  orders: new Counter("war_orders"),
  paid: new Counter("war_paid"),
  abandoned: new Counter("war_abandoned"),
  soldOut: new Counter("war_sold_out"),
  gaveUp: new Counter("war_gave_up"),
  rateLimited: new Counter("war_rate_limited"),
  serverErrors: new Rate("war_server_errors"),
  timeToAdmission: new Trend("war_time_to_admission", true),
  timeToOrder: new Trend("war_time_to_order", true),
};

export const users = new SharedArray("users", () => {
  const text = open(__ENV.USERS_CSV || "/loadtest/users.csv");
  return text
    .trim()
    .split("\n")
    .slice(1)
    .map((line) => {
      const [id, email, token] = line.trim().split(",");
      return { id, email, token };
    });
});

const USER_OFFSET = num("USER_OFFSET", 0);

export function requireUsers(count) {
  if (USER_OFFSET + count > users.length) {
    throw new Error(`need ${USER_OFFSET + count} users in USERS_CSV, found ${users.length}; run make seed-users N=${USER_OFFSET + count}`);
  }
}

export function currentUser() {
  return users[USER_OFFSET + exec.vu.idInTest - 1];
}

function params(token, name, extra) {
  return {
    headers: Object.assign({ Cookie: `access_token=${token}`, "Content-Type": "application/json" }, extra || {}),
    tags: { name },
  };
}

export function record(res) {
  metrics.serverErrors.add(res.status >= 500 || res.status === 0);
  if (res.status === 429) {
    metrics.rateLimited.add(1);
  }
  return res;
}

export function uuid() {
  const b = crypto.randomBytes(16);
  const v = new Uint8Array(b);
  v[6] = (v[6] & 0x0f) | 0x40;
  v[8] = (v[8] & 0x3f) | 0x80;
  const h = Array.from(v, (x) => x.toString(16).padStart(2, "0")).join("");
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

export function adminCookie() {
  const email = __ENV.ADMIN_EMAIL;
  const password = __ENV.ADMIN_PASSWORD;
  if (!email || !password) {
    throw new Error("set ADMIN_EMAIL and ADMIN_PASSWORD (an admin account, see make seed-admin)");
  }
  const res = http.post(`${API}/auth/login`, JSON.stringify({ email, password }), {
    headers: { "Content-Type": "application/json" },
    tags: { name: "setup" },
  });
  const cookie = res.cookies.access_token;
  if (res.status !== 200 || !cookie) {
    throw new Error(`admin login: ${res.status} ${res.body}`);
  }
  return cookie[0].value;
}

function adminCall(token, method, path, body) {
  const res = http.request(method, `${API}/admin${path}`, body === undefined ? null : JSON.stringify(body), params(token, "setup"));
  if (res.status >= 300) {
    throw new Error(`${method} /admin${path}: ${res.status} ${res.body}`);
  }
  return json(res);
}

export function createWarEvent(token, { name, categories, opensIn, admissionRate }) {
  const now = Date.now();
  const event = adminCall(token, "POST", "/events", {
    name: `${name} ${new Date(now).toISOString().slice(0, 19).replace("T", " ")}`,
    venue: "k6 Arena",
    sale_opens_at: new Date(now + opensIn * 1000).toISOString(),
    sale_closes_at: new Date(now + 6 * 3600 * 1000).toISOString(),
    starts_at: new Date(now + 24 * 3600 * 1000).toISOString(),
    admission_rate: admissionRate,
  });
  const created = categories.map((c) => adminCall(token, "POST", `/events/${event.id}/categories`, c));
  adminCall(token, "POST", `/events/${event.id}/publish`);
  return {
    id: event.id,
    slug: event.slug,
    opensAt: now + opensIn * 1000,
    categories: created.map((c) => ({ id: c.id, name: c.name, price: c.price, quota: c.quota })),
  };
}

export function eventStats(token, eventId) {
  return adminCall(token, "GET", `/events/${eventId}/stats`);
}

export function viewEvent(slug) {
  return record(http.get(`${API}/events/${slug}`, { tags: { name: "event_api" } }));
}

export function join(user, eventId) {
  for (let attempt = 0; attempt < 5; attempt++) {
    const res = record(http.post(`${API}/queue/${eventId}/join`, null, params(user.token, "queue_join")));
    if (res.status === 204) {
      metrics.joined.add(1);
      return true;
    }
    if (res.status === 409) {
      return false;
    }
    sleep(retryAfter(res, 2));
  }
  return false;
}

function retryAfter(res, fallback) {
  const header = Number(res.headers["Retry-After"]);
  const body = json(res);
  const seconds = (body && body.retry_after) || (Number.isFinite(header) && header > 0 ? header : fallback);
  return Math.max(2, seconds) * (0.9 + Math.random() * 0.3);
}

export function status(user, eventId) {
  const res = record(http.get(`${API}/queue/${eventId}/status`, params(user.token, "queue_status")));
  return { res, body: json(res) || {} };
}

export function waitForAdmission(user, eventId, deadline, onState) {
  while (Date.now() < deadline) {
    const { res, body } = status(user, eventId);
    if (onState && res.status === 200) {
      onState(body.state);
    }
    if (res.status === 200 && body.state === "admitted") {
      return body.admission_token;
    }
    if (res.status === 200 && body.state === "sold_out") {
      return null;
    }
    if (res.status === 404 && body.code === "not_in_queue") {
      join(user, eventId);
    }
    sleep(retryAfter(res, 3));
  }
  return undefined;
}

export function createOrder(user, eventId, items, admissionToken, key) {
  return record(
    http.post(`${API}/orders`, JSON.stringify({ event_id: eventId, items }), params(user.token, "order_create", {
      "Idempotency-Key": key || uuid(),
      "X-Admission-Token": admissionToken,
    })),
  );
}

export function pay(user, orderId) {
  return record(http.post(`${API}/orders/${orderId}/pay`, null, params(user.token, "order_pay")));
}

const STATUS_CODES = { settlement: "200", pending: "201", cancel: "200", expire: "407", deny: "202" };

export function signedNotification(order, status) {
  const key = __ENV.MOCK_PAYMENT_KEY;
  if (!key) {
    throw new Error("set MOCK_PAYMENT_KEY (the API must run with PAYMENT_PROVIDER=mock and the same key)");
  }
  const code = STATUS_CODES[status];
  const gross = `${order.total_amount}.00`;
  return JSON.stringify({
    order_id: order.id,
    transaction_id: `mock-${order.id}`,
    transaction_status: status,
    status_code: code,
    gross_amount: gross,
    fraud_status: status === "settlement" ? "accept" : "",
    signature_key: crypto.sha512(order.id + code + gross + key, "hex"),
  });
}

export function webhook(body) {
  return record(http.post(`${API}/payments/webhook`, body, { headers: { "Content-Type": "application/json" }, tags: { name: "webhook" } }));
}

export function getOrder(user, orderId) {
  const res = record(http.get(`${API}/orders/${orderId}`, params(user.token, "order_get")));
  return json(res) || {};
}

export function myOrders(user, eventId) {
  const res = record(http.get(`${API}/me/orders`, params(user.token, "my_orders")));
  const body = json(res) || {};
  if (res.status !== 200 || !Array.isArray(body.orders)) {
    return null;
  }
  return body.orders.filter((o) => o.event && o.event.id === eventId);
}

export function myTickets(user) {
  const res = record(http.get(`${API}/me/tickets`, params(user.token, "my_tickets")));
  const body = json(res) || {};
  if (res.status !== 200 || !Array.isArray(body.tickets)) {
    return null;
  }
  return body.tickets;
}

export function webhookRequest(body) {
  return {
    method: "POST",
    url: `${API}/payments/webhook`,
    body,
    params: { headers: { "Content-Type": "application/json" }, tags: { name: "webhook" } },
  };
}

export function orderRequest(user, eventId, items, admissionToken, key) {
  return {
    method: "POST",
    url: `${API}/orders`,
    body: JSON.stringify({ event_id: eventId, items }),
    params: params(user.token, "order_create", { "Idempotency-Key": key, "X-Admission-Token": admissionToken }),
  };
}

export function waitForStatus(user, orderId, want, tries) {
  for (let i = 0; i < tries; i++) {
    const order = getOrder(user, orderId);
    if (order.status === want) {
      return true;
    }
    sleep(1);
  }
  return false;
}

export function buy(user, event, { quantity, payRatio, deadline, payDelay, onState }) {
  const started = Date.now();
  const category = event.categories[Math.floor(Math.random() * event.categories.length)];
  const items = [{ category_id: category.id, quantity }];

  while (Date.now() < deadline) {
    const token = waitForAdmission(user, event.id, deadline, onState);
    if (token === null) {
      metrics.soldOut.add(1);
      return "sold_out";
    }
    if (token === undefined) {
      break;
    }
    metrics.admitted.add(1);
    metrics.timeToAdmission.add(Date.now() - Math.max(started, event.opensAt));

    const res = createOrder(user, event.id, items, token);
    if (res.status === 201) {
      const order = json(res);
      metrics.orders.add(1);
      metrics.timeToOrder.add(Date.now() - Math.max(started, event.opensAt));
      if (Math.random() >= payRatio) {
        metrics.abandoned.add(1);
        return "abandoned";
      }
      check(pay(user, order.id), { "pay 200": (r) => r.status === 200 });
      sleep(payDelay());
      check(webhook(signedNotification(order, "settlement")), { "webhook 200": (r) => r.status === 200 });
      const paid = waitForStatus(user, order.id, "PAID", 5);
      check(paid, { "order paid": (p) => p });
      if (paid) {
        metrics.paid.add(1);
      }
      return paid ? "paid" : "not_paid";
    }
    const body = json(res) || {};
    if (res.status === 409 && body.code === "sold_out") {
      sleep(retryAfter(res, 5));
      continue;
    }
    check(res, { "order accepted": () => false });
    sleep(retryAfter(res, 3));
  }
  metrics.gaveUp.add(1);
  return "gave_up";
}

import http from "k6/http";
import { check } from "k6";
import { Rate } from "k6/metrics";
import { API, BASE_URL, num, publishedEvent, summary } from "../lib/common.js";

const RATE = num("RATE", 1000);
const HOLD = __ENV.HOLD || "1m";
const PAGE_RATIO = num("PAGE_RATIO", 0.2);

const cacheHit = new Rate("event_api_cache_hit");

export const options = {
  scenarios: {
    refresh: {
      executor: "ramping-arrival-rate",
      startRate: Math.max(1, Math.round(RATE / 20)),
      timeUnit: "1s",
      preAllocatedVUs: Math.min(RATE, 1000),
      maxVUs: RATE * 3,
      stages: [
        { target: RATE, duration: "30s" },
        { target: RATE, duration: HOLD },
        { target: 0, duration: "10s" },
      ],
    },
  },
  thresholds: {
    "http_req_failed{name:event_api}": ["rate<0.01"],
    "http_req_duration{name:event_api}": ["p(95)<200"],
    "http_req_failed{name:event_page}": ["rate<0.01"],
    event_api_cache_hit: ["rate>0.95"],
  },
};

export function setup() {
  const event = publishedEvent(__ENV.EVENT_SLUG);
  return { slug: event.slug };
}

export default function (data) {
  const res = http.get(`${API}/events/${data.slug}`, { tags: { name: "event_api" } });
  check(res, { "event api 200": (r) => r.status === 200 });
  cacheHit.add(res.headers["X-Cache"] === "HIT");

  if (Math.random() < PAGE_RATIO) {
    const page = http.get(`${BASE_URL}/events/${data.slug}`, { tags: { name: "event_page" } });
    check(page, { "event page 200": (r) => r.status === 200 });
  }
}

export const handleSummary = summary("event-page");

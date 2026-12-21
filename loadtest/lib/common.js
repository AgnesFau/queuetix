import http from "k6/http";
import { textSummary } from "https://jslib.k6.io/k6-summary/0.1.0/index.js";

export const BASE_URL = (__ENV.BASE_URL || "http://localhost:8000").replace(/\/$/, "");
export const API = `${BASE_URL}/api`;
const RESULTS_DIR = __ENV.RESULTS_DIR || "/loadtest/results";

export function num(name, fallback) {
  const value = __ENV[name];
  if (value === undefined || value === "") {
    return fallback;
  }
  const n = Number(value);
  if (!Number.isFinite(n)) {
    throw new Error(`${name}=${value} is not a number`);
  }
  return n;
}

export function json(res) {
  try {
    return res.json();
  } catch (e) {
    return null;
  }
}

export function publishedEvent(slug) {
  if (slug) {
    const res = http.get(`${API}/events/${slug}`, { tags: { name: "setup" } });
    if (res.status !== 200) {
      throw new Error(`event ${slug}: ${res.status} ${res.body}`);
    }
    return res.json();
  }
  const res = http.get(`${API}/events`, { tags: { name: "setup" } });
  const events = (json(res) || {}).events || [];
  if (events.length === 0) {
    throw new Error("no published event; run make seed-events or set EVENT_SLUG");
  }
  return events[0];
}

export function summary(name) {
  return (data) => {
    const stamp = new Date().toISOString().replace(/[:.]/g, "-");
    return {
      stdout: textSummary(data, { indent: " ", enableColors: true }),
      [`${RESULTS_DIR}/${name}-${stamp}.json`]: JSON.stringify(data, null, 2),
    };
  };
}

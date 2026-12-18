import assert from "node:assert/strict";
import { test } from "node:test";

import { pollDelay, queueDelay } from "./polling.ts";

test("pollDelay slows down after the first attempts", () => {
  assert.equal(pollDelay(0), 2000);
  assert.equal(pollDelay(9), 2000);
  assert.equal(pollDelay(10), 5000);
});

test("queueDelay follows retry_after with half a second of jitter", () => {
  assert.equal(queueDelay(3, 0, 0), 2500);
  assert.equal(queueDelay(3, 0, 0.5), 3000);
  assert.equal(queueDelay(15, 99, 1), 15500);
});

test("queueDelay falls back when the server gave no interval", () => {
  assert.equal(queueDelay(null, 0, 0.5), 2000);
  assert.equal(queueDelay(undefined, 10, 0.5), 5000);
});

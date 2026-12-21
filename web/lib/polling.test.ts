import assert from "node:assert/strict";
import { test } from "node:test";

import { isFinalStatus, pollDelay, queueDelay } from "./polling.ts";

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

test("isFinalStatus stops polling on client errors but not on rate limits", () => {
  for (const [status, final] of [
    [400, true],
    [401, true],
    [404, true],
    [409, true],
    [429, false],
    [500, false],
    [503, false],
  ] as const) {
    assert.equal(isFinalStatus(status), final, String(status));
  }
});

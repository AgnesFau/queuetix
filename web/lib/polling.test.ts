import assert from "node:assert/strict";
import { test } from "node:test";

import { pollDelay } from "./polling.ts";

test("pollDelay slows down after the first attempts", () => {
  assert.equal(pollDelay(0), 2000);
  assert.equal(pollDelay(9), 2000);
  assert.equal(pollDelay(10), 5000);
});

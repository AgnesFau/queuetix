import assert from "node:assert/strict";
import { test } from "node:test";

import { formatRemaining, paymentDeadline, queueOpensAt, salePhase } from "./countdown.ts";

const opens = "2026-12-20T10:00:00Z";
const closes = "2026-12-21T10:00:00Z";

test("salePhase boundaries", () => {
  assert.equal(salePhase(Date.parse(opens) - 1, opens, closes), "upcoming");
  assert.equal(salePhase(Date.parse(opens), opens, closes), "open");
  assert.equal(salePhase(Date.parse(closes) - 1, opens, closes), "open");
  assert.equal(salePhase(Date.parse(closes), opens, closes), "closed");
});

test("the queue opens 15 minutes before the sale", () => {
  assert.equal(queueOpensAt(opens), Date.parse("2026-12-20T09:45:00Z"));
});

test("formatRemaining", () => {
  assert.equal(formatRemaining(0), "00:00:00");
  assert.equal(formatRemaining(-5000), "00:00:00");
  assert.equal(formatRemaining(1), "00:00:01");
  assert.equal(formatRemaining(3_661_000), "01:01:01");
  assert.equal(formatRemaining(90_061_000), "1 hari 01:01:01");
});

test("paymentDeadline is one minute before the hold ends", () => {
  assert.equal(paymentDeadline("2026-12-16T10:10:00Z"), Date.parse("2026-12-16T10:09:00Z"));
});

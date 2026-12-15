import assert from "node:assert/strict";
import { test } from "node:test";

import { buildOrder, CheckoutKey } from "./checkout.ts";

test("buildOrder leaves out empty categories", () => {
  assert.deepEqual(buildOrder("e", { a: 2, b: 0 }), { event_id: "e", items: [{ category_id: "a", quantity: 2 }] });
});

test("buildOrder refuses no tickets and more than four", () => {
  assert.equal(buildOrder("e", {}), null);
  assert.equal(buildOrder("e", { a: 0 }), null);
  assert.equal(buildOrder("e", { a: 3, b: 2 }), null);
  assert.notEqual(buildOrder("e", { a: 2, b: 2 }), null);
});

test("CheckoutKey is stable for retries and new for another order", () => {
  let n = 0;
  const keys = new CheckoutKey(() => `k${++n}`);
  const one = { event_id: "e", items: [{ category_id: "a", quantity: 1 }] };
  const two = { event_id: "e", items: [{ category_id: "a", quantity: 2 }] };
  assert.equal(keys.for(one), "k1");
  assert.equal(keys.for({ ...one }), "k1");
  assert.equal(keys.for(two), "k2");
  keys.reset();
  assert.equal(keys.for(two), "k3");
});

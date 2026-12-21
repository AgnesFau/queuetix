import assert from "node:assert/strict";
import { test } from "node:test";

import { percent } from "./admin-stats.ts";

test("percent rounds and stays between 0 and 100", () => {
  for (const [part, whole, want] of [
    [0, 10, 0],
    [1, 3, 33],
    [2, 3, 67],
    [10, 10, 100],
    [12, 10, 100],
    [-1, 10, 0],
    [5, 0, 0],
  ] as const) {
    assert.equal(percent(part, whole), want, `${part}/${whole}`);
  }
});

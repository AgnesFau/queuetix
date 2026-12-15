import assert from "node:assert/strict";
import { test } from "node:test";

import { safeNext, withNext } from "./next-path.ts";

const cases: [string | null, string][] = [
  ["/events/a?x=1", "/events/a?x=1"],
  [null, "/"],
  ["", "/"],
  ["events", "/"],
  ["https://evil.test", "/"],
  ["//evil.test", "/"],
  ["/\\evil.test", "/"],
  ["/\t/evil.test", "/"],
];

for (const [input, want] of cases) {
  test(`safeNext(${JSON.stringify(input)})`, () => {
    assert.equal(safeNext(input), want);
  });
}

test("withNext encodes the path and omits the default", () => {
  assert.equal(withNext("/login", "/"), "/login");
  assert.equal(withNext("/login", "/a?b=1&c=2"), "/login?next=%2Fa%3Fb%3D1%26c%3D2");
});

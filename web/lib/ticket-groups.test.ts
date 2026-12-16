import assert from "node:assert/strict";
import { test } from "node:test";

import { groupByEvent } from "./ticket-groups.ts";

test("groupByEvent keeps the order of events and tickets", () => {
  const ticket = (id: string, event: string) => ({ id, event: { id: event } });
  const groups = groupByEvent([ticket("1", "b"), ticket("2", "a"), ticket("3", "b")]);
  assert.deepEqual(
    groups.map((group) => [group.event.id, group.tickets.map((t) => t.id)]),
    [["b", ["1", "3"]], ["a", ["2"]]],
  );
  assert.deepEqual(groupByEvent([]), []);
});

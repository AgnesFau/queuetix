import assert from "node:assert/strict";
import { test } from "node:test";

import { type EventFields, fromWibInput, parseEventForm, toWibInput } from "./event-form.ts";

const valid: EventFields = {
  name: " Konser ",
  venue: "GBK",
  sale_opens_at: "2027-01-01T10:00",
  sale_closes_at: "2027-01-05T10:00",
  starts_at: "2027-01-10T19:00",
  admission_rate: "200",
};

test("WIB inputs convert both ways", () => {
  assert.equal(fromWibInput("2027-01-01T01:30"), "2026-12-31T18:30:00.000Z");
  assert.equal(toWibInput("2026-12-31T18:30:00Z"), "2027-01-01T01:30");
  assert.equal(fromWibInput(""), null);
  assert.equal(fromWibInput("2027-13-01T00:00"), null);
});

test("parseEventForm builds the payload", () => {
  assert.deepEqual(parseEventForm(valid).payload, {
    name: "Konser",
    venue: "GBK",
    sale_opens_at: "2027-01-01T03:00:00.000Z",
    sale_closes_at: "2027-01-05T03:00:00.000Z",
    starts_at: "2027-01-10T12:00:00.000Z",
    admission_rate: 200,
  });
});

const cases: [string, Partial<EventFields>, string[]][] = [
  ["empty text", { name: " ", venue: "" }, ["name", "venue"]],
  ["missing dates", { sale_opens_at: "", sale_closes_at: "", starts_at: "" }, ["sale_closes_at", "sale_opens_at", "starts_at"]],
  ["closes before it opens", { sale_closes_at: "2027-01-01T10:00" }, ["sale_closes_at"]],
  ["starts before the sale closes", { starts_at: "2027-01-05T09:59" }, ["starts_at"]],
  ["bad rate", { admission_rate: "1.5" }, ["admission_rate"]],
  ["zero rate", { admission_rate: "0" }, ["admission_rate"]],
];

for (const [name, changes, invalid] of cases) {
  test(`parseEventForm: ${name}`, () => {
    const { errors, payload } = parseEventForm({ ...valid, ...changes });
    assert.deepEqual(Object.keys(errors).sort(), invalid);
    assert.equal(payload, null);
  });
}

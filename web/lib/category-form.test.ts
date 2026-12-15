import assert from "node:assert/strict";
import { test } from "node:test";

import { parseCategoryForm } from "./category-form.ts";

test("parseCategoryForm builds the payload", () => {
  assert.deepEqual(parseCategoryForm({ name: " VIP ", price: "0", quota: "10" }).payload, { name: "VIP", price: 0, quota: 10 });
});

const cases: [string, { name: string; price: string; quota: string }, string[]][] = [
  ["all empty", { name: "", price: "", quota: "" }, ["name", "price", "quota"]],
  ["price with separators", { name: "A", price: "1.500.000", quota: "1" }, ["price"]],
  ["negative price", { name: "A", price: "-1", quota: "1" }, ["price"]],
  ["zero quota", { name: "A", price: "1", quota: "0" }, ["quota"]],
];

for (const [name, input, invalid] of cases) {
  test(`parseCategoryForm: ${name}`, () => {
    const { errors, payload } = parseCategoryForm(input);
    assert.deepEqual(Object.keys(errors).sort(), invalid);
    assert.equal(payload, null);
  });
}

import assert from "node:assert/strict";
import { test } from "node:test";

import { ApiError } from "./api.ts";
import { errorMessage, googleErrorMessage } from "./messages.ts";
import { validateRegister } from "./validation.ts";

const valid = { name: "Ana", email: "ana@example.com", password: "password1" };

const cases: { name: string; input: typeof valid; invalid: string[] }[] = [
  { name: "valid", input: valid, invalid: [] },
  { name: "email is trimmed", input: { ...valid, email: " ana@example.com " }, invalid: [] },
  { name: "everything empty", input: { name: " ", email: "", password: "" }, invalid: ["email", "name", "password"] },
  { name: "bad email", input: { ...valid, email: "ana" }, invalid: ["email"] },
  { name: "short password", input: { ...valid, password: "1234567" }, invalid: ["password"] },
  { name: "password at the byte limit", input: { ...valid, password: "a".repeat(72) }, invalid: [] },
  { name: "password over the byte limit", input: { ...valid, password: "é".repeat(37) }, invalid: ["password"] },
  { name: "long name", input: { ...valid, name: "a".repeat(101) }, invalid: ["name"] },
];

for (const tt of cases) {
  test(`validateRegister: ${tt.name}`, () => {
    assert.deepEqual(Object.keys(validateRegister(tt.input)).sort(), tt.invalid);
  });
}

test("errorMessage maps known codes and falls back", () => {
  assert.match(errorMessage(new ApiError(409, "email_taken", "x")), /sudah terdaftar/);
  assert.match(errorMessage(new ApiError(500, "internal_error", "secret detail")), /Terjadi kesalahan/);
  assert.match(errorMessage(new TypeError("boom")), /Terjadi kesalahan/);
});

test("googleErrorMessage handles none, known and unknown codes", () => {
  assert.equal(googleErrorMessage(null), null);
  assert.match(googleErrorMessage("google_denied") ?? "", /dibatalkan/);
  assert.match(googleErrorMessage("<script>") ?? "", /^Login Google gagal/);
});

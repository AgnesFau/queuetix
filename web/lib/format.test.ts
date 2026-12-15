import assert from "node:assert/strict";
import { test } from "node:test";

import { formatDateTime, formatRupiah } from "./format.ts";

test("formatRupiah", () => {
  assert.equal(formatRupiah(1500000).replace(/\s/g, " "), "Rp 1.500.000");
  assert.equal(formatRupiah(0), "Gratis");
});

test("formatDateTime shows WIB regardless of the server time zone", () => {
  assert.equal(formatDateTime("2026-12-31T18:30:00Z"), "Jumat, 1 Januari 2027, 01.30 WIB");
});

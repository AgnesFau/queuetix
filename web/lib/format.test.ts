import assert from "node:assert/strict";
import { test } from "node:test";

import { formatDateTime, formatMoney, formatRupiah, formatWait } from "./format.ts";

test("formatRupiah", () => {
  assert.equal(formatRupiah(1500000).replace(/\s/g, " "), "Rp 1.500.000");
  assert.equal(formatRupiah(0), "Gratis");
});

test("formatDateTime shows WIB regardless of the server time zone", () => {
  assert.equal(formatDateTime("2026-12-31T18:30:00Z"), "Jumat, 1 Januari 2027, 01.30 WIB");
});

test("formatWait rounds up to minutes", () => {
  assert.equal(formatWait(1), "kurang dari 1 menit");
  assert.equal(formatWait(59), "kurang dari 1 menit");
  assert.equal(formatWait(60), "sekitar 1 menit");
  assert.equal(formatWait(61), "sekitar 2 menit");
});

test("formatMoney shows zero as an amount", () => {
  assert.equal(formatMoney(0).replace(/\s/g, " "), "Rp 0");
  assert.equal(formatMoney(1500000).replace(/\s/g, " "), "Rp 1.500.000");
});

import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";

import { api, ApiError } from "./api.ts";

type Call = { url: string; init: RequestInit };

const realFetch = globalThis.fetch;
let calls: Call[] = [];

function stubFetch(respond: () => Response | Promise<Response>) {
  globalThis.fetch = async (input, init) => {
    calls.push({ url: String(input), init: init ?? {} });
    return respond();
  };
}

beforeEach(() => {
  calls = [];
  process.env.API_INTERNAL_URL = "http://api.test:8080/";
});

afterEach(() => {
  globalThis.fetch = realFetch;
  Reflect.deleteProperty(globalThis, "window");
});

test("server calls use API_INTERNAL_URL and forward the cookie", async () => {
  stubFetch(() => Response.json({ id: 1 }));

  const got = await api<{ id: number }>("/me", { cookie: "session=abc" });

  assert.deepEqual(got, { id: 1 });
  assert.equal(calls[0].url, "http://api.test:8080/me");
  assert.equal(new Headers(calls[0].init.headers).get("Cookie"), "session=abc");
});

test("browser calls go to /api on the same origin", async () => {
  Reflect.set(globalThis, "window", {});
  stubFetch(() => Response.json({}));

  await api("/events");

  assert.equal(calls[0].url, "/api/events");
  assert.equal(calls[0].init.credentials, "same-origin");
});

test("body is sent as JSON and custom headers are kept", async () => {
  stubFetch(() => Response.json({}, { status: 201 }));

  await api("/orders", { method: "POST", body: { qty: 2 }, headers: { "Idempotency-Key": "k1" } });

  const headers = new Headers(calls[0].init.headers);
  assert.equal(calls[0].init.method, "POST");
  assert.equal(calls[0].init.body, '{"qty":2}');
  assert.equal(headers.get("Content-Type"), "application/json");
  assert.equal(headers.get("Idempotency-Key"), "k1");
});

test("empty response resolves to undefined", async () => {
  stubFetch(() => new Response(null, { status: 204 }));

  assert.equal(await api("/auth/logout", { method: "POST" }), undefined);
});

const errorCases: { name: string; respond: () => Response; status: number; code: string }[] = [
  {
    name: "standard error body",
    respond: () => Response.json({ code: "sold_out", message: "no stock" }, { status: 409 }),
    status: 409,
    code: "sold_out",
  },
  {
    name: "non-JSON error body",
    respond: () => new Response("<h1>Bad Gateway</h1>", { status: 502 }),
    status: 502,
    code: "unknown_error",
  },
  {
    name: "JSON error body with another shape",
    respond: () => Response.json({ error: "nope" }, { status: 400 }),
    status: 400,
    code: "unknown_error",
  },
];

for (const tt of errorCases) {
  test(`error: ${tt.name}`, async () => {
    stubFetch(tt.respond);

    await assert.rejects(api("/x"), (err: unknown) => {
      assert.ok(err instanceof ApiError);
      assert.equal(err.status, tt.status);
      assert.equal(err.code, tt.code);
      return true;
    });
  });
}

test("network failure becomes ApiError with status 0", async () => {
  stubFetch(() => Promise.reject(new TypeError("fetch failed")));

  await assert.rejects(api("/x"), { name: "ApiError", status: 0, code: "network_error" });
});

test("abort is passed through unchanged", async () => {
  const controller = new AbortController();
  controller.abort();
  stubFetch(() => Promise.reject(controller.signal.reason));

  await assert.rejects(api("/x", { signal: controller.signal }), { name: "AbortError" });
});

test("missing API_INTERNAL_URL fails clearly on the server", async () => {
  delete process.env.API_INTERNAL_URL;

  await assert.rejects(api("/x"), /API_INTERNAL_URL is required/);
});

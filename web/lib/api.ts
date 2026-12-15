export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string, options?: ErrorOptions) {
    super(message, options);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

export type ApiOptions = Omit<RequestInit, "body" | "credentials"> & {
  body?: unknown;
  cookie?: string;
};

function baseUrl(): string {
  if (typeof window !== "undefined") {
    return "/api";
  }
  const url = process.env.API_INTERNAL_URL;
  if (!url) {
    throw new Error("API_INTERNAL_URL is required");
  }
  return url.replace(/\/+$/, "");
}

async function toApiError(res: Response): Promise<ApiError> {
  const body: unknown = await res.json().catch(() => null);
  if (
    typeof body === "object" &&
    body !== null &&
    "code" in body &&
    "message" in body &&
    typeof body.code === "string" &&
    typeof body.message === "string"
  ) {
    return new ApiError(res.status, body.code, body.message);
  }
  return new ApiError(res.status, "unknown_error", `request failed with status ${res.status}`);
}

let refreshing: Promise<void> | null = null;

async function rotateTokens(): Promise<void> {
  await navigator.locks.request("queuetix-refresh", async () => {
    await request("/auth/refresh", { method: "POST" });
  });
}

function refreshSession(): Promise<void> {
  refreshing ??= rotateTokens().finally(() => {
    refreshing = null;
  });
  return refreshing;
}

function isUnauthorized(err: unknown): boolean {
  return err instanceof ApiError && err.code === "unauthorized";
}

export async function api<T = void>(path: `/${string}`, options: ApiOptions = {}): Promise<T> {
  try {
    return await request<T>(path, options);
  } catch (err) {
    if (typeof window === "undefined" || !isUnauthorized(err)) {
      throw err;
    }
    await refreshSession();
    return request<T>(path, options);
  }
}

async function request<T>(path: `/${string}`, options: ApiOptions): Promise<T> {
  const { body, cookie, headers: initHeaders, ...init } = options;
  const url = baseUrl() + path;

  const headers = new Headers(initHeaders);
  headers.set("Accept", "application/json");
  if (body !== undefined) {
    headers.set("Content-Type", "application/json");
  }
  if (cookie) {
    headers.set("Cookie", cookie);
  }

  let res: Response;
  try {
    res = await fetch(url, {
      ...init,
      headers,
      credentials: "same-origin",
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (err) {
    if (init.signal?.aborted) {
      throw err;
    }
    throw new ApiError(0, "network_error", "could not reach the server", { cause: err });
  }

  if (!res.ok) {
    throw await toApiError(res);
  }
  const text = await res.text();
  return (text ? JSON.parse(text) : undefined) as T;
}

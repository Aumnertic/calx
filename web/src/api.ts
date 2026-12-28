export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(status === 409 ? "这条记录刚刚更新。请打开最新版本后重试。" : message);
    this.status = status;
  }
}

interface Options {
  method?: string;
  body?: unknown;
  key?: string;
  signal?: AbortSignal;
}

export async function api<T>(path: string, { method = "GET", body, key, signal }: Options = {}): Promise<T> {
  const headers: Record<string, string> = { "X-Cal-Request": "1" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (key) headers["Idempotency-Key"] = key;
  const timeout = AbortSignal.timeout(12_000);
  const response = await fetch(path, {
    headers, method, cache: "no-store", credentials: "same-origin",
    signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = await response.json().catch(() => null);
  if (!response.ok || !data) throw new ApiError(response.status, data?.error?.message ?? "calx 暂时无法完成请求。");
  return data as T;
}

/** Strictly GET-only fetch for read-only public share endpoints (/v1/public/:token/*). */
export async function apiPublic<T>(path: string, signal?: AbortSignal): Promise<T> {
  const timeout = AbortSignal.timeout(12_000);
  const response = await fetch(path, {
    method: "GET",
    cache: "no-store",
    credentials: "omit",
    signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
  });
  const data = await response.json().catch(() => null);
  if (!response.ok || !data) throw new ApiError(response.status, data?.error?.message ?? "共享链接无效或已失效。");
  return data as T;
}

export const requestKey = () =>
  "cal-web-" + Array.from(crypto.getRandomValues(new Uint32Array(4)), (w) => w.toString(16).padStart(8, "0")).join("");

const wait = (ms: number, signal: AbortSignal) => new Promise<void>((resolve) => {
  const finish = () => { clearTimeout(timer); resolve(); };
  const timer = setTimeout(finish, ms);
  signal.addEventListener("abort", finish, { once: true });
});

async function readEvents(body: ReadableStream<Uint8Array>, onChange: () => void, onActivity: () => void) {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let type = "";
  let hasData = false;
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) return;
      onActivity();
      buffer += decoder.decode(value, { stream: true });
      let end;
      while ((end = buffer.indexOf("\n")) !== -1) {
        const line = buffer.slice(0, end).replace(/\r$/, "");
        buffer = buffer.slice(end + 1);
        if (line === "") {
          if (type === "change" && hasData) onChange();
          type = "";
          hasData = false;
        } else if (line.startsWith("event:")) type = line.slice(6).trim();
        else if (line.startsWith("data:")) hasData = true;
      }
    }
  } finally {
    reader.releaseLock();
  }
}

interface ListenHandlers {
  path?: string;
  credentials?: RequestCredentials;
  onStatus: (status: "online" | "retry") => void;
  onChange: () => void;
  onUnauthorized?: () => void;
  onNotFound?: () => void;
}

/** SSE change feed with watchdog + exponential backoff. Resolves when `session` aborts. */
export async function listen(session: AbortSignal, handlers: ListenHandlers) {
  const path = handlers.path ?? "/v1/sync/stream";
  const credentials = handlers.credentials ?? "same-origin";
  let delay = 500;
  let firstConnect = true;
  while (!session.aborted) {
    const request = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const watchdog = () => {
      clearTimeout(timer);
      timer = setTimeout(() => request.abort(), 45_000);
    };
    try {
      watchdog();
      const response = await fetch(path, {
        headers: { Accept: "text/event-stream" },
        credentials,
        signal: AbortSignal.any([session, request.signal]),
        cache: "no-store",
      });
      if (session.aborted) return;
      if (response.status === 404 && handlers.onNotFound) {
        handlers.onNotFound();
        return;
      }
      if (response.status === 401 || response.status === 403) {
        handlers.onUnauthorized?.();
        return;
      }
      if (!response.ok || !response.body || !response.headers.get("content-type")?.startsWith("text/event-stream")) {
        throw new Error("SSE unavailable");
      }
      delay = 500;
      handlers.onStatus("online");
      if (!firstConnect) handlers.onChange();
      firstConnect = false;
      await readEvents(response.body, handlers.onChange, watchdog);
    } catch {
      if (session.aborted) return;
    } finally {
      clearTimeout(timer);
      request.abort();
    }
    if (session.aborted) return;
    handlers.onStatus("retry");
    await wait(delay, session);
    delay = Math.min(8000, delay * 2);
  }
}

import { afterEach, describe, expect, it, vi } from "vite-plus/test";
import { api, shortVersion, when } from "../src/api";

function fakeResponse(body: string, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    text: async () => body,
  } as unknown as Response;
}

type FetchFn = (input: string, init?: RequestInit) => Promise<Response>;

function stubFetch(body = "null", status = 200) {
  const mock = vi.fn<FetchFn>(async () => fakeResponse(body, status));
  vi.stubGlobal("fetch", mock);
  return mock;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("api endpoints", () => {
  it("GET /api/status", async () => {
    const fetchMock = stubFetch('{"ok":true}');
    await api.status();
    expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/status");
  });

  it("GET /api/sandboxes", async () => {
    const fetchMock = stubFetch('{"sandboxes":[],"count":0}');
    await api.sandboxes();
    expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/sandboxes");
  });

  it("POST /api/sandboxes/{name}/start", async () => {
    const fetchMock = stubFetch('{"ok":true,"name":"demo","action":"start"}');
    await api.startSandbox("demo");

    const [path, init] = fetchMock.mock.calls[0]!;
    expect(path).toBe("/api/sandboxes/demo/start");
    expect(init?.method).toBe("POST");
  });

  it("POST /api/sandboxes/{name}/stop and encodes the name", async () => {
    const fetchMock = stubFetch('{"ok":true,"name":"a b","action":"stop"}');
    await api.stopSandbox("a b");

    const [path, init] = fetchMock.mock.calls[0]!;
    expect(path).toBe("/api/sandboxes/a%20b/stop");
    expect(init?.method).toBe("POST");
  });

  it("POST /api/sandboxes/{name}/remove", async () => {
    const fetchMock = stubFetch('{"ok":true,"name":"demo","action":"remove"}');
    await api.removeSandbox("demo");

    const [path, init] = fetchMock.mock.calls[0]!;
    expect(path).toBe("/api/sandboxes/demo/remove");
    expect(init?.method).toBe("POST");
  });

  it("POST /api/sandboxes/{name}/exec encodes the name", async () => {
    const fetchMock = stubFetch('{"ok":true,"name":"a b","action":"exec"}');
    await api.execSandbox("a b");

    const [path, init] = fetchMock.mock.calls[0]!;
    expect(path).toBe("/api/sandboxes/a%20b/exec");
    expect(init?.method).toBe("POST");
  });

  it("GET /api/activity", async () => {
    const fetchMock = stubFetch('{"allowed":[],"blocked":[]}');
    await api.activity();
    expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/activity");
  });

  it("GET /api/settings", async () => {
    const fetchMock = stubFetch('{"settings":{},"path":""}');
    await api.getSettings();
    expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/settings");
  });

  it("reports a bare HTTP status when the error body is empty", async () => {
    stubFetch("", 500);
    await expect(api.status()).rejects.toThrow("HTTP 500");
  });

  it("keeps the body message when the error JSON has no error field", async () => {
    stubFetch('{"kind":"timeout"}', 504);
    await expect(api.status()).rejects.toMatchObject({ message: '{"kind":"timeout"}' });
  });
});

describe("when", () => {
  it("renders an em dash for a missing timestamp", () => {
    expect(when(undefined)).toBe("—");
  });

  it("returns the input when it cannot be parsed", () => {
    expect(when("not-a-date")).toBe("not-a-date");
  });

  it("formats a valid timestamp", () => {
    const out = when("2026-11-29T17:55:00Z");
    expect(out).not.toBe("—");
    expect(out).not.toBe("2026-11-29T17:55:00Z");
    expect(out).toMatch(/2026/);
  });
});

describe("shortVersion", () => {
  it("returns the banner unchanged when it has no version", () => {
    expect(shortVersion("sbx dev build")).toBe("sbx dev build");
  });

  it("returns an empty string for an empty banner", () => {
    expect(shortVersion("")).toBe("");
  });
});

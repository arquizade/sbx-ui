import { afterEach, describe, expect, it, vi } from "vite-plus/test";
import { ApiError, api, shortVersion } from "../src/api";

// The wrapper only reads ok, status and text(), so a literal is enough and
// avoids depending on a global Response being present in the jsdom environment.
function fakeResponse(body: string, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    text: async () => body,
  } as unknown as Response;
}

type FetchFn = (input: string, init?: RequestInit) => Promise<Response>;

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("request wrapper", () => {
  it("parses the JSON body of a successful response", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => fakeResponse('{"rules":[],"fetchedAt":"now"}')),
    );

    await expect(api.policy()).resolves.toEqual({ rules: [], fetchedAt: "now" });
  });

  it("resolves to undefined when the body is empty", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => fakeResponse("")),
    );

    await expect(api.status()).resolves.toBeUndefined();
  });

  it("throws ApiError carrying status, kind and the server message", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        fakeResponse('{"error":"context deadline exceeded","kind":"timeout"}', 504),
      ),
    );

    const err = await api.sandboxes().then(
      () => null,
      (e: unknown) => e,
    );

    expect(err).toBeInstanceOf(ApiError);
    const apiErr = err as ApiError;
    expect(apiErr.status).toBe(504);
    expect(apiErr.kind).toBe("timeout");
    expect(apiErr.message).toBe("context deadline exceeded");
    expect(apiErr.name).toBe("ApiError");
  });

  it("keeps the raw body when an error response is not JSON", async () => {
    // A proxy or panic page can produce HTML; the message must stay useful.
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => fakeResponse("Bad Gateway", 502)),
    );

    const err = (await api.policy().then(
      () => null,
      (e: unknown) => e,
    )) as ApiError;

    expect(err.message).toBe("Bad Gateway");
    expect(err.status).toBe(502);
    expect(err.kind).toBe("");
  });

  it("sends settings as a JSON PUT to /api/settings", async () => {
    const fetchMock = vi.fn<FetchFn>(async () =>
      fakeResponse(
        '{"settings":{"binary":"sbx","cloud":true,"timeoutSeconds":30},"path":"/tmp/s.json","uiVersion":"0.1.0"}',
      ),
    );
    vi.stubGlobal("fetch", fetchMock);

    await api.saveSettings({ binary: "sbx", cloud: true, timeoutSeconds: 30 });

    const [path, init] = fetchMock.mock.calls[0]!;
    expect(path).toBe("/api/settings");
    expect(init?.method).toBe("PUT");
    const body = init?.body;
    // Narrowing keeps the assertion honest and avoids String() on a BodyInit.
    if (typeof body !== "string") throw new Error("body must be a string");
    expect(JSON.parse(body)).toEqual({
      binary: "sbx",
      cloud: true,
      timeoutSeconds: 30,
    });
  });
});

describe("shortVersion", () => {
  it("extracts the version from the full CLI banner", () => {
    expect(shortVersion("sbx version v0.54.1 3df896d5784")).toBe("v0.54.1");
  });

  it("returns an empty string when there is no banner", () => {
    expect(shortVersion(undefined)).toBe("");
  });
});

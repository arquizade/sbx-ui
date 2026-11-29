import { afterEach, describe, expect, it, vi } from "vite-plus/test";
import { ApiError, api } from "../src/api";

function fakeResponse(body: string, status: number): Response {
  return {
    ok: false,
    status,
    text: async () => body,
  } as unknown as Response;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("error body without kind", () => {
  it("defaults kind to an empty string", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => fakeResponse('{"error":"boom"}', 500)),
    );

    const err = (await api.status().then(
      () => null,
      (e: unknown) => e,
    )) as ApiError;

    expect(err).toBeInstanceOf(ApiError);
    expect(err.message).toBe("boom");
    expect(err.kind).toBe("");
    expect(err.status).toBe(500);
  });
});

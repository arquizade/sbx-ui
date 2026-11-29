import { renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vite-plus/test";
import { useAsync } from "../src/hooks";

describe("useAsync rejection handling", () => {
  it("stringifies a rejection that is not an Error", async () => {
    const load = vi.fn(() => Promise.reject("plain string failure"));
    const { result } = renderHook(() => useAsync(load));

    await waitFor(() => expect(result.current.error).toBe("plain string failure"));
    expect(result.current.data).toBeNull();
  });
});

import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vite-plus/test";
import { useAsync } from "../src/hooks";

describe("useAsync", () => {
  it("starts loading, then exposes the resolved value", async () => {
    const load = vi.fn(async () => "ok");
    const { result } = renderHook(() => useAsync(load));

    expect(result.current.loading).toBe(true);
    expect(result.current.data).toBeNull();
    expect(result.current.error).toBeNull();

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.data).toBe("ok");
    expect(result.current.error).toBeNull();
    expect(load).toHaveBeenCalledTimes(1);
  });

  it("surfaces a rejection as a message string", async () => {
    const { result } = renderHook(() =>
      useAsync(async () => {
        throw new Error("boom");
      }),
    );

    await waitFor(() => expect(result.current.error).toBe("boom"));
    expect(result.current.data).toBeNull();
    expect(result.current.loading).toBe(false);
  });

  it("refetches when reload is called", async () => {
    let calls = 0;
    const load = vi.fn(async () => ++calls);
    const { result } = renderHook(() => useAsync(load));

    await waitFor(() => expect(result.current.data).toBe(1));

    act(() => result.current.reload());

    await waitFor(() => expect(result.current.data).toBe(2));
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("clears a previous error on retry", async () => {
    let attempt = 0;
    const load = vi.fn(async () => {
      attempt += 1;
      if (attempt === 1) throw new Error("first call fails");
      return "recovered";
    });
    const { result } = renderHook(() => useAsync(load));

    await waitFor(() => expect(result.current.error).toBe("first call fails"));

    act(() => result.current.reload());

    await waitFor(() => expect(result.current.data).toBe("recovered"));
    expect(result.current.error).toBeNull();
  });
});

import { renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vite-plus/test";
import { useAsync } from "../src/hooks";

describe("useAsync after unmount", () => {
  it("ignores a result that arrives once the component is gone", async () => {
    let settle: (value: string) => void = () => {};
    const load = vi.fn(
      () =>
        new Promise<string>((resolve) => {
          settle = resolve;
        }),
    );

    const { result, unmount } = renderHook(() => useAsync(load));
    unmount();

    settle("late value");
    await Promise.resolve();
    await Promise.resolve();

    // No state was written after unmount, so the snapshot is unchanged.
    expect(result.current.data).toBeNull();
    expect(result.current.loading).toBe(true);
  });

  it("ignores a rejection that arrives once the component is gone", async () => {
    let fail: (reason: Error) => void = () => {};
    const load = vi.fn(
      () =>
        new Promise<string>((_, reject) => {
          fail = reject;
        }),
    );

    const { result, unmount } = renderHook(() => useAsync(load));
    unmount();

    fail(new Error("too late"));
    await Promise.resolve();
    await Promise.resolve();

    expect(result.current.error).toBeNull();
    expect(result.current.loading).toBe(true);
  });
});

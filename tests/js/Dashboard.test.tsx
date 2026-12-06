import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

vi.mock("@/App", () => ({ default: () => <p>dashboard shell</p> }));

import Dashboard from "@/pages/Dashboard";

afterEach(cleanup);

describe("Dashboard page", () => {
  it("renders the application shell", () => {
    render(<Dashboard />);

    expect(screen.getByText("dashboard shell")).toBeTruthy();
  });
});

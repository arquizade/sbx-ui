import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

const { policyMock, addMock, checkMock } = vi.hoisted(() => ({
  policyMock: vi.fn(),
  addMock: vi.fn(),
  checkMock: vi.fn(),
}));

vi.mock("../src/api", () => ({
  api: { policy: policyMock, addPolicyRule: addMock, checkPolicy: checkMock },
  when: () => "Nov 29, 2026",
}));

import Policy from "../src/views/Policy";

const RULES = {
  rules: [
    {
      id: "r1",
      name: "allow-net",
      policy_id: "local",
      scope: "global",
      applies_to: "all",
      resource_type: "network",
      decision: "allow",
      resources: ["api.example.com:443"],
      origin: "local",
      layer: "local",
      status: "active",
      editable: true,
      provenance: { created_via: "default" },
      actions: ["net:connect:tcp"],
    },
  ],
  fetchedAt: "2026-11-29T17:55:00Z",
};

beforeEach(() => {
  policyMock.mockReset().mockResolvedValue(RULES);
  addMock.mockReset().mockResolvedValue({ ok: true });
  checkMock.mockReset().mockResolvedValue({ result: "  Allowed: api.example.com:443" });
});

afterEach(cleanup);

describe("policy tools", () => {
  it("adds a rule with trimmed comma-separated hosts and reloads", async () => {
    render(<Policy />);
    await screen.findByText("allow-net");

    fireEvent.change(screen.getByLabelText("New rule decision"), { target: { value: "deny" } });
    fireEvent.change(screen.getByLabelText("Rule sandbox"), { target: { value: " demo " } });
    fireEvent.change(screen.getByLabelText("Rule hosts"), {
      target: { value: " a:443, b:443 ,, " },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add rule" }));

    await waitFor(() => expect(addMock).toHaveBeenCalledWith("deny", "demo", ["a:443", "b:443"]));
    await waitFor(() => expect(policyMock).toHaveBeenCalledTimes(2));
  });

  it("requires at least one host", async () => {
    render(<Policy />);
    await screen.findByText("allow-net");

    fireEvent.change(screen.getByLabelText("Rule hosts"), { target: { value: " , " } });
    fireEvent.click(screen.getByRole("button", { name: "Add rule" }));

    expect(await screen.findByText("Enter at least one host or CIDR.")).toBeTruthy();
    expect(addMock).not.toHaveBeenCalled();
  });

  it("shows add failures for Error and non-Error rejections", async () => {
    addMock.mockRejectedValueOnce(new Error("rule conflict"));
    render(<Policy />);
    await screen.findByText("allow-net");

    fireEvent.change(screen.getByLabelText("Rule hosts"), { target: { value: "a" } });
    fireEvent.click(screen.getByRole("button", { name: "Add rule" }));
    expect(await screen.findByText("rule conflict")).toBeTruthy();

    addMock.mockRejectedValueOnce("plain failure");
    fireEvent.click(screen.getByRole("button", { name: "Add rule" }));
    expect(await screen.findByText("plain failure")).toBeTruthy();
  });

  it("checks a target, renders the result and clears it", async () => {
    render(<Policy />);
    await screen.findByText("allow-net");

    fireEvent.change(screen.getByLabelText("Check target"), {
      target: { value: " api.example.com:443 " },
    });
    fireEvent.change(screen.getByLabelText("Check sandbox"), { target: { value: "demo" } });
    fireEvent.click(screen.getByRole("button", { name: "Check access" }));

    expect(await screen.findByText(/Allowed: api.example.com:443/)).toBeTruthy();
    expect(checkMock).toHaveBeenCalledWith("api.example.com:443", "demo");

    fireEvent.click(screen.getByRole("button", { name: "Clear check result" }));
    expect(screen.queryByText(/Allowed: api.example.com:443/)).toBeNull();
  });

  it("requires a check target", async () => {
    render(<Policy />);
    await screen.findByText("allow-net");

    fireEvent.click(screen.getByRole("button", { name: "Check access" }));
    expect(await screen.findByText("Enter a host, IP, CIDR or URL.")).toBeTruthy();
    expect(checkMock).not.toHaveBeenCalled();
  });

  it("shows check failures for Error and non-Error rejections", async () => {
    checkMock.mockRejectedValueOnce(new Error("check failed"));
    render(<Policy />);
    await screen.findByText("allow-net");

    fireEvent.change(screen.getByLabelText("Check target"), { target: { value: "x" } });
    fireEvent.click(screen.getByRole("button", { name: "Check access" }));
    expect(await screen.findByText("check failed")).toBeTruthy();

    checkMock.mockRejectedValueOnce("plain check failure");
    fireEvent.click(screen.getByRole("button", { name: "Check access" }));
    expect(await screen.findByText("plain check failure")).toBeTruthy();
  });
});

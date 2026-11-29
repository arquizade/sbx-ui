import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";
import type { Rule } from "../src/api";

const { policyMock } = vi.hoisted(() => ({ policyMock: vi.fn() }));

vi.mock("../src/api", () => ({
  api: { policy: policyMock },
  when: () => "Nov 29, 2026",
}));

import Policy from "../src/views/Policy";

function rule(overrides: Partial<Rule> = {}): Rule {
  return {
    id: "uuid-1",
    name: "rule-one",
    policy_id: "default",
    scope: "global",
    applies_to: "all",
    resource_type: "network",
    decision: "allow",
    resources: ["api.example.com:443"],
    origin: "user",
    layer: "local",
    status: "active",
    editable: true,
    provenance: { created_via: "added" },
    actions: ["net:connect:tcp"],
    ...overrides,
  };
}

const DEFAULT_RULES: Rule[] = [
  rule({ id: "uuid-allow", name: "allow-net", resources: ["api.example.com:443"] }),
  rule({
    id: "uuid-deny",
    name: "deny-net",
    decision: "deny",
    resources: ["evil.example.com:443"],
  }),
  rule({
    id: "uuid-fs",
    name: "fs-read",
    resource_type: "filesystem:read",
    resources: ["/tmp"],
  }),
];

function respond(rules: Rule[]) {
  return Promise.resolve({ rules, fetchedAt: "2026-11-29T17:55:00Z" });
}

beforeEach(() => {
  policyMock.mockReset().mockImplementation(() => respond(DEFAULT_RULES));
});

afterEach(cleanup);

async function renderPolicy() {
  render(<Policy />);
  await screen.findByText("allow-net");
}

describe("Policy view", () => {
  it("renders every rule with the summary counts", async () => {
    await renderPolicy();

    expect(screen.getByText("deny-net")).toBeTruthy();
    expect(screen.getByText("fs-read")).toBeTruthy();
    expect(screen.getByText(/3 rules · 2 allow · 1 deny/)).toBeTruthy();
  });

  it("filters by decision", async () => {
    await renderPolicy();

    fireEvent.change(screen.getByLabelText("Filter by decision"), {
      target: { value: "deny" },
    });

    expect(screen.queryByText("allow-net")).toBeNull();
    expect(screen.getByText("deny-net")).toBeTruthy();
  });

  it("filters by resource type", async () => {
    await renderPolicy();

    fireEvent.change(screen.getByLabelText("Filter by resource type"), {
      target: { value: "filesystem" },
    });

    expect(screen.queryByText("allow-net")).toBeNull();
    expect(screen.getByText("fs-read")).toBeTruthy();
  });

  it("filters by text across name, scope and resources", async () => {
    await renderPolicy();

    fireEvent.change(screen.getByPlaceholderText("Filter rules…"), {
      target: { value: "evil" },
    });

    expect(screen.getByText("deny-net")).toBeTruthy();
    expect(screen.queryByText("allow-net")).toBeNull();
  });

  it("combines filters", async () => {
    await renderPolicy();

    fireEvent.change(screen.getByLabelText("Filter by resource type"), {
      target: { value: "network" },
    });
    fireEvent.change(screen.getByLabelText("Filter by decision"), {
      target: { value: "allow" },
    });

    expect(screen.getByText("allow-net")).toBeTruthy();
    expect(screen.queryByText("deny-net")).toBeNull();
    expect(screen.queryByText("fs-read")).toBeNull();
  });

  it("shows the empty state when nothing matches", async () => {
    await renderPolicy();

    fireEvent.change(screen.getByPlaceholderText("Filter rules…"), {
      target: { value: "no-such-rule" },
    });

    expect(screen.getByText("No rule matches these filters.")).toBeTruthy();
  });

  it("shows a different empty state when there are no rules at all", async () => {
    policyMock.mockImplementation(() => respond([]));

    render(<Policy />);

    expect(await screen.findByText("No policy rules defined.")).toBeTruthy();
  });

  it("shows an error box and retries when the CLI fails", async () => {
    policyMock.mockRejectedValueOnce(new Error("sbx policy ls failed"));

    render(<Policy />);

    expect(await screen.findByText("sbx policy ls failed")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => expect(policyMock).toHaveBeenCalledTimes(2));
  });

  it("marks read-only inactive rules and expands long resource lists", async () => {
    policyMock.mockImplementation(() =>
      respond([
        rule({
          id: "uuid-rich",
          name: "rich-rule",
          editable: false,
          status: "inactive",
          applies_to: "demo-sandbox",
          provenance: null,
          origin: "built-in",
          resources: ["a:1", "b:2", "c:3", "d:4", "e:5"],
        }),
      ]),
    );

    render(<Policy />);
    await screen.findByText("rich-rule");

    expect(screen.getByText("read-only")).toBeTruthy();
    expect(screen.getByText("inactive")).toBeTruthy();
    expect(screen.getByText("demo-sandbox")).toBeTruthy();
    // provenance is null, so the origin label is shown instead.
    expect(screen.getByText("built-in")).toBeTruthy();

    // Three chips are shown, the rest sit behind the expander.
    expect(screen.getByText("+2 more")).toBeTruthy();
    fireEvent.click(screen.getByText("+2 more"));
    expect(screen.getByText("e:5")).toBeTruthy();
  });

  it("falls back to em dashes for every empty field", async () => {
    policyMock.mockImplementation(() =>
      respond([
        rule({
          id: "uuid-blank",
          name: "blank-rule",
          scope: "",
          resource_type: "",
          decision: "",
          status: "",
          applies_to: "",
          resources: [],
          provenance: null,
          origin: "",
        }),
        // An empty id exercises the row-key fallback to the name.
        rule({ id: "", name: "name-only" }),
      ]),
    );

    render(<Policy />);
    await screen.findByText("blank-rule");

    // scope, type, source and status all fall back, plus the empty resource list.
    expect(screen.getAllByText("—").length).toBe(5);
    expect(screen.getByText("name-only")).toBeTruthy();
  });

  it("falls back to the rule id, an em dash for origin and for no resources", async () => {
    policyMock.mockImplementation(() =>
      respond([
        rule({
          id: "uuid-anon",
          name: "",
          resources: [],
          provenance: null,
          origin: undefined as unknown as string,
        }),
      ]),
    );

    render(<Policy />);
    // The name falls back to the id, so both cells show the same text.
    await screen.findAllByText("uuid-anon");
    expect(screen.getAllByText("uuid-anon")).toHaveLength(2);
    // One dash for the empty resource list, one for the missing origin.
    expect(screen.getAllByText("—").length).toBe(2);
  });
});

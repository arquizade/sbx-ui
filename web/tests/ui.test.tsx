import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";
import { Box } from "lucide-react";
import { Badge, Button, Empty, ErrorBox, Filter, Loading, Panel } from "../src/ui";

afterEach(cleanup);

describe("Badge", () => {
  it("defaults to the muted tone", () => {
    render(<Badge>plain</Badge>);
    expect(screen.getByText("plain").className).toContain("text-slate-400");
  });

  it("applies the requested tone", () => {
    render(<Badge tone="ok">fine</Badge>);
    expect(screen.getByText("fine").className).toContain("text-emerald-300");
  });
});

describe("Panel", () => {
  it("renders a bare panel", () => {
    render(<Panel title="Only title">body text</Panel>);
    expect(screen.getByRole("heading", { name: "Only title" })).toBeTruthy();
    expect(screen.getByText("body text")).toBeTruthy();
  });

  it("renders subtitle, actions and icon", () => {
    render(
      <Panel
        title="Full"
        subtitle="A subtitle"
        icon={Box}
        actions={<button type="button">action</button>}
      >
        content
      </Panel>,
    );
    expect(screen.getByText("A subtitle")).toBeTruthy();
    expect(screen.getByRole("button", { name: "action" })).toBeTruthy();
  });

  it("drops the rounding when bled to the window edge", () => {
    const { container } = render(
      <Panel title="Bled" bleed>
        content
      </Panel>,
    );
    const section = container.querySelector("section");
    expect(section?.className).toContain("border-y");
    expect(section?.className).not.toContain("rounded-lg");
  });

  it("keeps the border and rounding by default", () => {
    const { container } = render(<Panel title="Boxed">content</Panel>);
    const section = container.querySelector("section");
    expect(section?.className).toContain("rounded-lg");
    expect(section?.className).not.toContain("border-y");
  });
});

describe("Loading", () => {
  it("uses a default label", () => {
    render(<Loading />);
    expect(screen.getByRole("status").textContent).toContain("Loading…");
  });

  it("accepts a custom label", () => {
    render(<Loading label="Fetching…" />);
    expect(screen.getByRole("status").textContent).toContain("Fetching…");
  });
});

describe("Empty", () => {
  it("renders its message", () => {
    render(<Empty>nothing here</Empty>);
    expect(screen.getByText("nothing here")).toBeTruthy();
  });
});

describe("ErrorBox", () => {
  it("uses the default title and no retry button", () => {
    render(<ErrorBox message="boom" />);
    expect(screen.getByText("Request failed")).toBeTruthy();
    expect(screen.getByText("boom")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("accepts a custom title and calls onRetry", () => {
    const onRetry = vi.fn();
    render(<ErrorBox title="Custom" message="bang" onRetry={onRetry} />);

    expect(screen.getByText("Custom")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });
});

describe("Filter", () => {
  it("uses the default placeholder and reports typing", () => {
    const onChange = vi.fn();
    render(<Filter value="" onChange={onChange} />);

    const input = screen.getByPlaceholderText("Filter…");
    fireEvent.change(input, { target: { value: "abc" } });
    expect(onChange).toHaveBeenCalledWith("abc");
  });

  it("accepts a custom placeholder and value", () => {
    render(<Filter value="kept" onChange={() => {}} placeholder="Search…" />);
    const input = screen.getByPlaceholderText("Search…") as HTMLInputElement;
    expect(input.value).toBe("kept");
  });
});

describe("Button", () => {
  it("renders the ghost variant by default and fires onClick", () => {
    const onClick = vi.fn();
    render(<Button onClick={onClick}>Ghost</Button>);

    const btn = screen.getByRole("button", { name: "Ghost" });
    expect(btn.className).toContain("bg-transparent");
    fireEvent.click(btn);
    expect(onClick).toHaveBeenCalledTimes(1);
  });

  it("renders the primary variant", () => {
    render(<Button variant="primary">Primary</Button>);
    expect(screen.getByRole("button", { name: "Primary" }).className).toContain("text-emerald-300");
  });

  it("honours disabled", () => {
    const onClick = vi.fn();
    render(
      <Button onClick={onClick} disabled>
        Off
      </Button>,
    );

    const btn = screen.getByRole("button", { name: "Off" }) as HTMLButtonElement;
    expect(btn.disabled).toBe(true);
    fireEvent.click(btn);
    expect(onClick).not.toHaveBeenCalled();
  });
});

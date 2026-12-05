import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { TabsContent, TabsList, TabsRoot, TabsTrigger } from "./tabs";

function ExampleTabs(): React.ReactElement {
  return (
    <TabsRoot defaultValue="today">
      <TabsList aria-label="Example tabs">
        <TabsTrigger value="today">Today</TabsTrigger>
        <TabsTrigger value="applications">Applications</TabsTrigger>
      </TabsList>
      <TabsContent value="today">Today content</TabsContent>
      <TabsContent value="applications">Applications content</TabsContent>
    </TabsRoot>
  );
}

describe("Tabs", () => {
  it("selects the first tab by default and shows its content", () => {
    render(<ExampleTabs />);
    expect(screen.getByRole("tab", { name: "Today" }).getAttribute("aria-selected")).toBe("true");
    expect(screen.getByText("Today content")).not.toBeNull();
  });

  it("moves selection with arrow keys and switches content", async () => {
    const user = userEvent.setup();
    render(<ExampleTabs />);

    screen.getByRole("tab", { name: "Today" }).focus();
    await user.keyboard("{ArrowRight}");

    const applicationsTab = screen.getByRole("tab", { name: "Applications" });
    expect(document.activeElement).toBe(applicationsTab);
    expect(applicationsTab.getAttribute("aria-selected")).toBe("true");
    expect(screen.getByText("Applications content")).not.toBeNull();
    expect(screen.queryByText("Today content")).toBeNull();
  });

  it.each([
    ["pills", "rounded-full", "data-[state=active]:bg-text"],
    ["segmented", "rounded-lg", "data-[state=active]:bg-surface"],
    ["segmentedFill", "flex-auto", "data-[state=active]:bg-surface"],
  ] as const)("the %s variant styles its triggers", (variant, shape, active) => {
    render(
      <TabsRoot defaultValue="a">
        <TabsList aria-label="Views" variant={variant}>
          <TabsTrigger value="a">A (3)</TabsTrigger>
        </TabsList>
      </TabsRoot>,
    );
    const tab = screen.getByRole("tab", { name: "A (3)" });
    expect(tab.className).toContain(shape);
    expect(tab.className).toContain(active);
    expect(tab.className).toContain("min-h-11");
  });

  it("the pills variant is the default", () => {
    render(
      <TabsRoot defaultValue="a">
        <TabsList aria-label="Views">
          <TabsTrigger value="a">A</TabsTrigger>
        </TabsList>
      </TabsRoot>,
    );
    expect(screen.getByRole("tab", { name: "A" }).className).toContain("rounded-full");
  });
});
